package histogram

import (
	"math"
	"slices"
	"sync"

	"github.com/andreyvit/mvp/mvpmetrics"
)

type Histogram struct {
	name       string
	help       string
	bounds     []float64
	labelNames []string
	mu         sync.Mutex
	root       seriesNode
	series     []*seriesNode
}

type seriesNode struct {
	children map[string]*seriesNode
	labels   []string
	buckets  []uint64
	sum      float64
}

func New(reg *mvpmetrics.Registry, name, help string, bounds []float64, labelNames []string) *Histogram {
	h := &Histogram{
		name:       name,
		help:       help,
		bounds:     slices.Clone(bounds),
		labelNames: slices.Clone(labelNames),
	}
	for i, bound := range bounds {
		if math.IsNaN(bound) || math.IsInf(bound, 0) || (i > 0 && bound <= bounds[i-1]) {
			panic("histogram bounds must be finite and strictly increasing")
		}
	}
	reg.Add(h)
	return h
}

func (h *Histogram) Name() string { return h.name }

func (h *Histogram) Observe(value float64, labels ...string) {
	if len(labels) != len(h.labelNames) {
		panic("invalid number of histogram label values")
	}
	i, _ := slices.BinarySearch(h.bounds, value)
	if math.IsNaN(value) {
		i = len(h.bounds)
	}
	h.mu.Lock()
	s := h.lookupSeries(labels)
	s.buckets[i]++
	s.sum += value
	h.mu.Unlock()
}

func (h *Histogram) lookupSeries(labels []string) *seriesNode {
	s := &h.root
	for _, label := range labels {
		child := s.children[label]
		if child == nil {
			if s.children == nil {
				s.children = make(map[string]*seriesNode)
			}
			child = &seriesNode{}
			s.children[label] = child
		}
		s = child
	}
	if s.buckets == nil {
		s.buckets = make([]uint64, len(h.bounds)+1)
		s.labels = slices.Clone(labels)
		h.series = append(h.series, s)
	}
	return s
}

func (h *Histogram) WriteMetricTo(mw *mvpmetrics.Writer) {
	h.mu.Lock()
	series := slices.Clone(h.series)
	h.mu.Unlock()
	if len(series) == 0 {
		return
	}
	slices.SortFunc(series, func(a, b *seriesNode) int { return slices.Compare(a.labels, b.labels) })
	mw.WriteHeader(h.name, "histogram", h.help)
	buckets := make([]mvpmetrics.Bucket, len(h.bounds))
	for _, s := range series {
		h.mu.Lock()
		var count uint64
		for i, bound := range h.bounds {
			count += s.buckets[i]
			buckets[i] = mvpmetrics.Bucket{UpperBound: bound, Count: count}
		}
		count += s.buckets[len(h.bounds)]
		sum := s.sum
		h.mu.Unlock()
		mw.WriteHistogram(h.name, h.labelNames, s.labels, buckets, sum, count)
	}
}
