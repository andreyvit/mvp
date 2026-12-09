package mvpmetrics

import (
	"math"
	"runtime/metrics"
	"slices"
	"strings"
	"testing"
)

func TestRuntimeHistogramRebucketing(t *testing.T) {
	inf := math.Inf(1)
	for _, tc := range []struct {
		unit        string
		boundaries  []float64
		counts      []uint64
		wantBounds  []float64
		wantBuckets []Bucket
		count       uint64
		sum         float64
	}{
		{"bytes", []float64{1, 2, 3, 4, inf}, []uint64{1, 2, 3, 4}, []float64{1, 2, 4, inf}, []Bucket{{math.Nextafter(2, 1), 1}, {math.Nextafter(4, 2), 6}}, 10, 27},
		{"seconds", []float64{math.Inf(-1), 0, 0.0625, 0.125, 1, 16, inf}, []uint64{0, 1, 2, 3, 4, 5}, []float64{0, 0.0625, 1, inf}, []Bucket{{math.Nextafter(0.0625, 0), 1}, {math.Nextafter(1, 0), 6}}, 15, 9.3125},
	} {
		t.Run(tc.unit, func(t *testing.T) {
			bounds := runtimeHistogramBounds(tc.boundaries, tc.unit)
			if !slices.Equal(bounds, tc.wantBounds) {
				t.Fatalf("bounds = %v, want %v", bounds, tc.wantBounds)
			}
			buckets, count, sum := runtimeHistogramBuckets(&metrics.Float64Histogram{Buckets: tc.boundaries, Counts: tc.counts}, bounds)
			if !slices.Equal(buckets, tc.wantBuckets) || count != tc.count || sum != tc.sum {
				t.Fatalf("buckets = %v, count = %d, sum = %g; want %v, %d, %g", buckets, count, sum, tc.wantBuckets, tc.count, tc.sum)
			}
		})
	}
}

func TestWriteGoMetricsNativeFamilies(t *testing.T) {
	var snapshot Snapshot
	var mw Writer
	mw.ResetSnapshot(&snapshot)
	WriteGoMetrics(&mw)
	series := func(name, typ, source string) Series {
		t.Helper()
		f := snapshot.Families[name]
		if f == nil || f.Name != name || f.Type != typ || !strings.Contains(f.Help, source) || len(f.Series) != 1 {
			t.Fatalf("%s: %+v", name, f)
		}
		return f.Series[0]
	}
	goroutines := series("go_sched_goroutines_goroutines", "gauge", "/sched/goroutines:goroutines")
	if goroutines.Value < 1 {
		t.Fatalf("goroutines = %g", goroutines.Value)
	}
	allocs := series("go_gc_heap_allocs_bytes_total", "counter", "/gc/heap/allocs:bytes")
	hist := series("go_gc_heap_allocs_by_size_bytes", "histogram", "/gc/heap/allocs-by-size:bytes")
	if hist.Value != allocs.Value || len(hist.Buckets) < 2 {
		t.Fatalf("allocation histogram = %+v, allocated bytes = %g", hist, allocs.Value)
	}
	if last := hist.Buckets[len(hist.Buckets)-1]; last != (Bucket{math.Inf(1), hist.Count}) {
		t.Fatalf("last bucket = %+v, count = %d", last, hist.Count)
	}
	for name := range snapshot.Families {
		if strings.HasPrefix(name, "go_memstats_") || name == "go_info" || name == "go_goroutines" || name == "go_threads" || name == "go_gc_duration_seconds" {
			t.Errorf("unexpected legacy family %q", name)
		}
	}
}
