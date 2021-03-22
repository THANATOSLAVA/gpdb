package executor

import "fmt"

// AddColumnQuery represents DDL query to add a column to table
type AddColumnQuery struct {
	table  *TableExpression
	column *ColumnExpression
}

// NewAddColumnQuery creates AddColumnQuery instance
func NewAddColumnQuery(table *TableExpression, column *ColumnExpression) *AddColumnQuery {
	return &AddColumnQuery{
		table:  table,
		column: column,
	}
}

// Construct builds the DDL query
func (acq *AddColumnQuery) Construct() string {
	return fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s", acq.table.String(), acq.column.String())
}

// IsDDL returns whether query is DDL, so no EXPLAIN is needed
func (acq *AddColumnQuery) IsDDL() bool {
	return true
}
