package common

import (
	"bytes"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	"github.com/pivotal/gp-stream-server/utils/codec/csv"
	"github.com/pkg/errors"
	"sync/atomic"
)

var _ TupleFormatter = (*TupleFormatterCSV)(nil)

type TupleFormatterCSV struct {
	format    *shared.CSVTargetDataFormat
	firstLine *int32
	writer    *csv.Writer
	buffer    *bytes.Buffer
}

func (t *TupleFormatterCSV) FormatTuple(tuple Tuple) ([]byte, error) {
	t.buffer.Reset()
	if t.format.Header && atomic.CompareAndSwapInt32(t.firstLine, 1, 0) {
		// writer the header first...
		headerTuple := NewTuple()
		for _, column := range t.format.Columns {
			headerTuple.AddColumn(column.Name, "text", column.Alias)
		}
		if err := t.formatTuple(headerTuple); err != nil {
			return nil, err
		}
	}
	if err := t.formatTuple(tuple); err != nil {
		return nil, err
	}
	t.writer.Flush()
	return t.buffer.Bytes(), nil
}

func (t *TupleFormatterCSV) formatTuple(tuple Tuple) error {
	var records []interface{}
	for _, column := range t.format.Columns {
		columnValue, ok := tuple.GetColumn(column.Name)
		if !ok {
			return errors.Errorf("column:%s missing in tuple", column)
		}
		// maybe we can do more things here according to column type,
		// such as serialize date to different format, "yyyy-MM-dd","yyyy-MM-dd HH"...etc...
		value := columnValue.Value
		if value == nil && t.format.Null != "" {
			records = append(records, t.format.Null)
		} else {
			records = append(records, value)
		}
	}
	return t.writer.Write(records)
}

func NewTupleFormatterCSV(format *shared.CSVTargetDataFormat) *TupleFormatterCSV {
	firstLine := new(int32)
	*firstLine = 1

	b := new(bytes.Buffer)
	w := csv.NewWriter(b)
	if format.Delimiter != "" {
		w.Comma = []rune(format.Delimiter)[0]
	}
	if format.Quote != "" {
		w.Quote = format.Quote[0]
	}
	if format.Escape != "" {
		w.Escape = format.Escape[0]
	}
	return &TupleFormatterCSV{format: format, firstLine: firstLine, writer: w, buffer: b}
}
