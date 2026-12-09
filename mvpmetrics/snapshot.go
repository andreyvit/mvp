package mvpmetrics

type Snapshot struct {
	Families map[string]*Family
}

type Family struct {
	Name   string
	Type   string
	Help   string
	Series []Series
}

type Series struct {
	Labels  map[string]string
	Value   float64
	Count   uint64
	Buckets []Bucket
}

type Bucket struct {
	UpperBound float64
	Count      uint64
}

func (s *Snapshot) family(name, typ string) *Family {
	f := s.Families[name]
	if f == nil {
		f = &Family{Name: name, Type: typ}
		s.Families[name] = f
	}
	return f
}

func (f *Family) addSeries(labelNames, labelValues []string, series Series) {
	if len(labelNames) > 0 {
		series.Labels = make(map[string]string, len(labelNames))
		for i, name := range labelNames {
			series.Labels[name] = labelValues[i]
		}
	}
	f.Series = append(f.Series, series)
}
