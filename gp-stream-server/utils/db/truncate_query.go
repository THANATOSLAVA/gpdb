package db

import "fmt"

var _ SQLQuery = (*TruncateQuery)(nil)

// TruncateQuery represents a TRUNCATE SQL query
type TruncateQuery struct {
	table *TableExpression
}

// NewTruncateQuery creates TruncateQuery
func NewTruncateQuery(table *TableExpression) *TruncateQuery {
	return &TruncateQuery{
		table: table,
	}
}

// Construct constructs the query
func (tq *TruncateQuery) Construct() string {
	return fmt.Sprintf("TRUNCATE TABLE %s", tq.table)
}

// IsDDL returns whether query is DDL, so no EXPLAIN is needed
func (tq *TruncateQuery) IsDDL() bool {
	return true
}
