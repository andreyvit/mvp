package mvpmetrics

import (
	"bytes"
	"math"
	"reflect"
	"testing"
)

func TestWriterHistogramTextAndSnapshot(t *testing.T) {
	const help = "wait\\time\nin seconds"
	labels := []string{"a\"b\\c\nd"}
	buckets := []Bucket{{UpperBound: 0.5, Count: 2}}
	var mw Writer
	emit := func() {
		mw.WriteHeader("wait_seconds", "histogram", help)
		mw.WriteHistogram("wait_seconds", []string{"queue"}, labels, buckets, 2.25, 3)
	}
	var buf bytes.Buffer
	mw.Reset(&buf)
	emit()
	if err := mw.Flush(); err != nil {
		t.Fatal(err)
	}
	const want = `# HELP wait_seconds wait\\time\nin seconds
# TYPE wait_seconds histogram
wait_seconds_bucket{queue="a\"b\\c\nd",le="0.5"} 2
wait_seconds_bucket{queue="a\"b\\c\nd",le="+Inf"} 3
wait_seconds_sum{queue="a\"b\\c\nd"} 2.25
wait_seconds_count{queue="a\"b\\c\nd"} 3
`
	if buf.String() != want {
		t.Fatalf("scrape:\n%s\nwant:\n%s", buf.String(), want)
	}
	var snapshot Snapshot
	mw.ResetSnapshot(&snapshot)
	emit()
	labels[0] = "reused"
	buckets[0].Count = 0
	family := &Family{Name: "wait_seconds", Type: "histogram", Help: help, Series: []Series{{
		Labels: map[string]string{"queue": "a\"b\\c\nd"}, Value: 2.25, Count: 3,
		Buckets: []Bucket{{UpperBound: 0.5, Count: 2}, {UpperBound: math.Inf(1), Count: 3}},
	}}}
	if got := snapshot.Families[family.Name]; !reflect.DeepEqual(got, family) {
		t.Fatalf("family = %+v, want %+v", got, family)
	}
}

func TestWriterResetsBetweenSnapshotsAndText(t *testing.T) {
	var mw Writer
	var snapshot Snapshot
	mw.ResetSnapshot(&snapshot)
	mw.WriteInt("queued", nil, nil, -2)
	mw.WriteUint("queued", nil, nil, 3)
	mw.WriteFloat("queued", nil, nil, 1.5)
	want := []Series{{Value: -2}, {Value: 3}, {Value: 1.5}}
	if got := snapshot.Families["queued"]; got == nil || got.Type != "untyped" || !reflect.DeepEqual(got.Series, want) {
		t.Fatalf("queued = %+v", got)
	}
	mw.ResetSnapshot(&snapshot)
	var buf bytes.Buffer
	mw.Reset(&buf)
	mw.WriteUint("requests_total", nil, nil, math.MaxUint64)
	if err := mw.Flush(); err != nil {
		t.Fatal(err)
	}
	if buf.String() != "requests_total 18446744073709551615\n" || len(snapshot.Families) != 0 {
		t.Fatalf("text = %q, snapshot = %+v", buf.String(), snapshot)
	}
}
