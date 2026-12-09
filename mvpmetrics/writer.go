package mvpmetrics

import (
	"bytes"
	"io"
	"math"
	"strconv"
	"strings"
)

var escapeHelp = strings.NewReplacer(`\`, `\\`, "\n", `\n`)
var escapeLabel = strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`)

type Writer struct {
	w             io.Writer
	buf           bytes.Buffer
	prefix        string
	snapshot      *Snapshot
	typedFamilies map[string]bool
}

func (mw *Writer) Reset(w io.Writer) {
	mw.w = w
	mw.buf.Reset()
	mw.snapshot = nil
	clear(mw.typedFamilies)
}

func (mw *Writer) ResetSnapshot(s *Snapshot) {
	mw.Reset(nil)
	s.Families = make(map[string]*Family)
	mw.snapshot = s
}

func (mw *Writer) Flush() error {
	b := mw.buf.Bytes()
	if len(b) == 0 {
		return nil
	}
	_, err := mw.w.Write(b)
	return err
}

func (mw *Writer) SetPrefix(prefix string) string {
	old := mw.prefix
	mw.prefix = prefix
	return old
}

func (mw *Writer) WriteHeader(name string, typ, help string) {
	if mw.snapshot != nil {
		f := mw.snapshot.family(name, typ)
		f.Type, f.Help = typ, help
		return
	}
	if mw.typedFamilies == nil {
		mw.typedFamilies = make(map[string]bool)
	}
	mw.typedFamilies[name] = typ != "untyped"
	mw.buf.WriteString("# HELP ")
	mw.buf.WriteString(name)
	mw.buf.WriteByte(' ')
	escapeHelp.WriteString(&mw.buf, help)
	mw.buf.WriteByte('\n')
	mw.buf.WriteString("# TYPE ")
	mw.buf.WriteString(name)
	mw.buf.WriteByte(' ')
	mw.buf.WriteString(typ)
	mw.buf.WriteByte('\n')
}

func (mw *Writer) WriteFloat(name string, labelNames []string, labelValues []string, value float64) {
	if mw.snapshot != nil {
		mw.snapshot.family(name, "untyped").addSeries(labelNames, labelValues, Series{Value: value})
		return
	}
	mw.startMetric(name, labelNames, labelValues, "", 0)
	format := byte('f')
	if mw.typedFamilies[name] {
		format = 'g'
	}
	mw.endFloat(value, format)
}

func (mw *Writer) WriteInt(name string, labelNames []string, labelValues []string, value int64) {
	if mw.snapshot != nil {
		mw.snapshot.family(name, "untyped").addSeries(labelNames, labelValues, Series{Value: float64(value)})
		return
	}
	mw.startMetric(name, labelNames, labelValues, "", 0)
	mw.buf.Write(strconv.AppendInt(mw.buf.AvailableBuffer(), value, 10))
	mw.buf.WriteByte('\n')
}

func (mw *Writer) WriteUint(name string, labelNames []string, labelValues []string, value uint64) {
	if mw.snapshot != nil {
		mw.snapshot.family(name, "untyped").addSeries(labelNames, labelValues, Series{Value: float64(value)})
		return
	}
	mw.startMetric(name, labelNames, labelValues, "", 0)
	mw.endUint(value)
}

func (mw *Writer) WriteHistogram(name string, labelNames, labelValues []string, buckets []Bucket, sum float64, count uint64) {
	inf := Bucket{UpperBound: math.Inf(1), Count: count}
	if mw.snapshot != nil {
		all := make([]Bucket, len(buckets)+1)
		copy(all, buckets)
		all[len(buckets)] = inf
		mw.snapshot.family(name, "histogram").addSeries(labelNames, labelValues, Series{Buckets: all, Value: sum, Count: count})
		return
	}
	bucketName := name + "_bucket"
	for _, b := range buckets {
		mw.startMetric(bucketName, labelNames, labelValues, "le", b.UpperBound)
		mw.endUint(b.Count)
	}
	mw.startMetric(bucketName, labelNames, labelValues, "le", inf.UpperBound)
	mw.endUint(count)
	mw.writeSumAndCount(name, labelNames, labelValues, sum, count)
}

func (mw *Writer) writeSumAndCount(name string, labelNames, labelValues []string, sum float64, count uint64) {
	mw.startMetric(name+"_sum", labelNames, labelValues, "", 0)
	mw.endFloat(sum, 'g')
	mw.startMetric(name+"_count", labelNames, labelValues, "", 0)
	mw.endUint(count)
}

func (mw *Writer) startMetric(name string, labelNames []string, labelValues []string, extraLabel string, extraValue float64) {
	mw.buf.WriteString(name)
	if len(labelNames) > 0 || extraLabel != "" {
		mw.buf.WriteByte('{')
		for i, ln := range labelNames {
			if i > 0 {
				mw.buf.WriteByte(',')
			}
			mw.buf.WriteString(ln)
			mw.buf.WriteString(`="`)
			escapeLabel.WriteString(&mw.buf, labelValues[i])
			mw.buf.WriteByte('"')
		}
		if extraLabel != "" {
			if len(labelNames) > 0 {
				mw.buf.WriteByte(',')
			}
			mw.buf.WriteString(extraLabel)
			mw.buf.WriteString(`="`)
			mw.buf.Write(strconv.AppendFloat(mw.buf.AvailableBuffer(), extraValue, 'g', -1, 64))
			mw.buf.WriteByte('"')
		}
		mw.buf.WriteByte('}')
	}
	mw.buf.WriteByte(' ')
}

func (mw *Writer) endUint(value uint64) {
	mw.buf.Write(strconv.AppendUint(mw.buf.AvailableBuffer(), value, 10))
	mw.buf.WriteByte('\n')
}

func (mw *Writer) endFloat(value float64, format byte) {
	if format == 'g' && value == 0 {
		mw.buf.WriteByte('0')
	} else {
		mw.buf.Write(strconv.AppendFloat(mw.buf.AvailableBuffer(), value, format, -1, 64))
	}
	mw.buf.WriteByte('\n')
}
