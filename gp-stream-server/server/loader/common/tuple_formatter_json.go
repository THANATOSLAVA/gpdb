package common

import (
	"encoding/json"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
)

var _ TupleFormatter = (*TupleFormatterJson)(nil)

type TupleFormatterJson struct {
	format *shared.JSONTargetDataFormat
}

func (t *TupleFormatterJson) FormatTuple(tuple Tuple) ([]byte, error) {
	columns := t.format.GetColumns()
	m := map[string]interface{}{}
	for _, column := range columns {
		if value, ok := tuple.GetColumn(column.Name); ok {
			m[column.Alias] = value.Value
		}
	}
	bs, err := json.Marshal(m)
	if err != nil {
		return nil, err
	}
	if t.format.IsJsonLines {
		bs = append(bs, t.format.NewLine...)
	}
	return bs, nil
}

func NewTupleFormatterJson(format *shared.JSONTargetDataFormat) *TupleFormatterJson {
	return &TupleFormatterJson{format: format}
}
