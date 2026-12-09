package histogram

import (
	"math"
	"reflect"
	"sync"
	"testing"

	"github.com/andreyvit/mvp/mvpmetrics"
)

func scrape(reg *mvpmetrics.Registry) map[string]*mvpmetrics.Family {
	var mw mvpmetrics.Writer
	var snapshot mvpmetrics.Snapshot
	mw.ResetSnapshot(&snapshot)
	reg.WriteMetricsTo(&mw)
	return snapshot.Families
}

func TestHistogramLabeledSeries(t *testing.T) {
	reg := &mvpmetrics.Registry{}
	h := New(reg, "latency", "Request latency", []float64{1, 2}, []string{"queue"})
	if families := scrape(reg); len(families) != 0 {
		t.Fatalf("before first observation: %v", families)
	}
	for _, value := range []float64{0.5, 1, 1.5, 2, 3} {
		h.Observe(value, "slow")
	}
	h.Observe(1.25, "fast")
	want := []mvpmetrics.Series{
		{Labels: map[string]string{"queue": "fast"}, Value: 1.25, Count: 1, Buckets: []mvpmetrics.Bucket{{UpperBound: 1}, {UpperBound: 2, Count: 1}, {UpperBound: math.Inf(1), Count: 1}}},
		{Labels: map[string]string{"queue": "slow"}, Value: 8, Count: 5, Buckets: []mvpmetrics.Bucket{{UpperBound: 1, Count: 2}, {UpperBound: 2, Count: 4}, {UpperBound: math.Inf(1), Count: 5}}},
	}
	family := scrape(reg)["latency"]
	if family == nil || family.Type != "histogram" || family.Help != "Request latency" || !reflect.DeepEqual(family.Series, want) {
		t.Fatalf("latency = %+v, want series %+v", family, want)
	}
}

func TestHistogramConcurrentObservationsAndScrapes(t *testing.T) {
	reg := &mvpmetrics.Registry{}
	h := New(reg, "items", "", []float64{1}, nil)
	h.Observe(1)
	check := func() uint64 {
		t.Helper()
		s := scrape(reg)["items"].Series[0]
		if len(s.Buckets) != 2 || s.Buckets[0].Count != s.Count || s.Buckets[1].Count != s.Count || s.Value != float64(s.Count) {
			t.Fatalf("inconsistent scrape: %+v", s)
		}
		return s.Count
	}
	var workers sync.WaitGroup
	for range 4 {
		workers.Go(func() {
			for range 1000 {
				h.Observe(1)
			}
		})
	}
	for range 50 {
		check()
	}
	workers.Wait()
	if count := check(); count != 4001 {
		t.Fatalf("final count = %d, want 4001", count)
	}
}

func TestHistogramRejectsInvalidInputs(t *testing.T) {
	for _, tc := range []struct {
		name   string
		bounds []float64
		labels []string
	}{
		{"duplicate bounds", []float64{1, 1}, nil}, {"descending bounds", []float64{2, 1}, nil},
		{"infinite bound", []float64{math.Inf(1)}, nil}, {"NaN bound", []float64{math.NaN()}, nil},
		{"label count", []float64{1}, []string{"extra"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Fatal("expected panic")
				}
			}()
			h := New(&mvpmetrics.Registry{}, "items", "", tc.bounds, nil)
			h.Observe(1, tc.labels...)
		})
	}
}
