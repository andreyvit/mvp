package mvpmetrics

import (
	"math"
	"runtime/metrics"
	"slices"
)

func runtimeHistogramWriter(index int, key, unit string, indexes map[string]int) runtimeWriteFunc {
	probe := []metrics.Sample{{Name: key}}
	metrics.Read(probe)
	bounds := runtimeHistogramBounds(probe[0].Value.Float64Histogram().Buckets, unit)
	var sumKey string
	switch key {
	case "/gc/heap/allocs-by-size:bytes":
		sumKey = "/gc/heap/allocs:bytes"
	case "/gc/heap/frees-by-size:bytes":
		sumKey = "/gc/heap/frees:bytes"
	}
	sumIndex, found := indexes[sumKey]
	return func(mw *Writer, name string, s *runtimeRead) {
		hist := s.samples[index].Value.Float64Histogram()
		buckets, count, sum := runtimeHistogramBuckets(hist, bounds)
		if sumKey != "" {
			sum = 0
			if found {
				sum = runtimeScalar(s.samples[sumIndex].Value)
			}
		}
		mw.WriteHistogram(name, nil, nil, buckets, sum, count)
	}
}

func runtimeHistogramBuckets(hist *metrics.Float64Histogram, bounds []float64) ([]Bucket, uint64, float64) {
	buckets := make([]Bucket, 0, len(bounds)-1)
	var count, groupCount uint64
	var sum float64
	group := 0
	for i, n := range hist.Counts {
		count += n
		groupCount += n
		lower, upper := bounds[group], bounds[group+1]
		if hist.Buckets[i+1] != upper && i+1 != len(hist.Counts) {
			continue
		}
		if groupCount != 0 {
			sum += lower * float64(groupCount)
		}
		if !math.IsInf(upper, 1) {
			buckets = append(buckets, Bucket{UpperBound: math.Nextafter(upper, lower), Count: count})
		}
		group++
		groupCount = 0
	}
	return buckets, count, sum
}

func runtimeHistogramBounds(bounds []float64, unit string) []float64 {
	if math.IsInf(bounds[0], -1) {
		bounds = bounds[1:]
	}
	var factor float64
	switch unit {
	case "bytes":
		factor = 2
	case "seconds":
		factor = 10
	default:
		return slices.Clone(bounds)
	}
	grouped := []float64{bounds[0]}
	for _, next := range bounds[1:] {
		last := grouped[len(grouped)-1]
		if last >= 0 && next < last*factor || last < 0 && next < last/factor {
			continue
		}
		grouped = append(grouped, next)
	}
	if unit == "seconds" {
		for i, bound := range grouped {
			if bound > 1 {
				grouped[i] = math.Inf(1)
				return grouped[:i+1]
			}
		}
	}
	return grouped
}
