package mvpmetrics

import (
	"path"
	"regexp"
	"runtime/metrics"
	"slices"
	"strings"
	"sync"
)

type runtimeCollector struct {
	template         []metrics.Sample
	families         []runtimeFamily
	mu               sync.Mutex
	counterHighWater map[int]float64
}

type runtimeFamily struct {
	name, typ, help string
	write           runtimeWriteFunc
}

type runtimeWriteFunc func(*Writer, string, *runtimeRead)

type runtimeRead struct {
	samples  []metrics.Sample
	counters []float64
}

var goRuntimeCollector = sync.OnceValue(newRuntimeCollector)
var runtimePathReplacer = strings.NewReplacer("/", "_", "-", "_")
var runtimeUnitReplacer = strings.NewReplacer("-", "_", "*", "_", "/", "_per_")
var validRuntimeMetricName = regexp.MustCompile(`^[a-zA-Z_:][a-zA-Z0-9_:]*$`)

func WriteGoMetrics(mw *Writer) {
	c := goRuntimeCollector()
	s := runtimeRead{
		samples:  slices.Clone(c.template),
		counters: make([]float64, len(c.template)),
	}
	c.readCountersAndSamples(&s)
	for _, f := range c.families {
		mw.WriteHeader(f.name, f.typ, f.help)
		f.write(mw, f.name, &s)
	}
}

func (c *runtimeCollector) readCountersAndSamples(s *runtimeRead) {
	c.mu.Lock()
	defer c.mu.Unlock()
	metrics.Read(s.samples)
	for i, last := range c.counterHighWater {
		if value := runtimeScalar(s.samples[i].Value); value > last {
			last = value
			c.counterHighWater[i] = value
		}
		s.counters[i] = last
	}
}

func newRuntimeCollector() *runtimeCollector {
	descs := metrics.All()
	indexes := make(map[string]int, len(descs))
	c := &runtimeCollector{template: make([]metrics.Sample, len(descs)), counterHighWater: make(map[int]float64)}
	for i, d := range descs {
		indexes[d.Name] = i
		c.template[i].Name = d.Name
	}
	for i, d := range descs {
		key, unit, _ := strings.Cut(d.Name, ":")
		unit = runtimeUnitReplacer.Replace(unit)
		subsystem := runtimePathReplacer.Replace(path.Dir(key[1:]))
		f := runtimeFamily{
			name: "go_" + subsystem + "_" + strings.ReplaceAll(path.Base(key), "-", "_") + "_" + unit,
			help: d.Description + " Sourced from " + d.Name + ".",
		}
		if !validRuntimeMetricName.MatchString(f.name) {
			continue
		}
		switch d.Kind {
		case metrics.KindFloat64Histogram:
			f.typ = "histogram"
			f.write = runtimeHistogramWriter(i, d.Name, unit, indexes)
		case metrics.KindFloat64, metrics.KindUint64:
			if d.Cumulative {
				f.name += "_total"
				f.typ = "counter"
				c.counterHighWater[i] = 0
				f.write = func(mw *Writer, name string, s *runtimeRead) { mw.WriteFloat(name, nil, nil, s.counters[i]) }
			} else {
				f.typ = "gauge"
				f.write = func(mw *Writer, name string, s *runtimeRead) {
					mw.WriteFloat(name, nil, nil, runtimeScalar(s.samples[i].Value))
				}
			}
		default:
			continue
		}
		c.families = append(c.families, f)
	}
	slices.SortFunc(c.families, func(a, b runtimeFamily) int {
		return strings.Compare(a.name, b.name)
	})
	return c
}

func runtimeScalar(v metrics.Value) float64 {
	if v.Kind() == metrics.KindUint64 {
		return float64(v.Uint64())
	}
	return v.Float64()
}
