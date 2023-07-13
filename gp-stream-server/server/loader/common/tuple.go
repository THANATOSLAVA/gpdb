package common

import "strings"

type Tuple interface {
	AddColumn(columnName string, columnType string, columnValue interface{})
	GetColumn(columnName string) (columnValue ColumnValue, ok bool)
}

type ColumnValue struct {
	Type  string
	Value interface{}
}

type TupleImpl struct {
	values map[string]ColumnValue
}

func (t *TupleImpl) AddColumn(columnName string, columnType string, columnValue interface{}) {
	columnName = standardize(columnName)
	t.values[columnName] = ColumnValue{Type: columnType, Value: columnValue}
}

func (t *TupleImpl) GetColumn(columnName string) (value ColumnValue, ok bool) {
	columnName = standardize(columnName)
	value, ok = t.values[columnName]
	return
}

func NewTuple() Tuple {
	return &TupleImpl{values: map[string]ColumnValue{}}
}

// standardize removes the leading spaces and trailing spaces of columnName and parse column name to lowercase
func standardize(columnName string) string {
	return strings.ToLower(strings.TrimSpace(columnName))
}
