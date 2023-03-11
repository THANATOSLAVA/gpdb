package db

import (
	"fmt"
	"strings"
)

var _ SQLQuery = (*AddColumnQuery)(nil)

// AddColumnQuery represents DDL query to add a column to table
type AddColumnQuery struct {
	table   *TableExpression
	columns []*ColumnExpression
}

// NewAddColumnQuery creates AddColumnQuery instance
func NewAddColumnQuery(table *TableExpression, column ...*ColumnExpression) *AddColumnQuery {
	cols := make([]*ColumnExpression, 0, len(column))
	for _, col := range column {
		if col != nil {
			cols = append(cols, col)
		}
	}

	return &AddColumnQuery{
		table:   table,
		columns: cols,
	}
}

// Construct builds the DDL query
func (acq *AddColumnQuery) Construct() string {
	columns := make([]string, 0, len(acq.columns))
	for _, column := range acq.columns {
		columns = append(columns, column.String())
	}

	Exp := strings.Join(columns, ", ADD COLUMN ")

	sqlString := fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s", acq.table.String(), Exp)

	return sqlString
}

// IsDDL returns whether query is DDL, so no EXPLAIN is needed
func (acq *AddColumnQuery) IsDDL() bool {
	return true
}
