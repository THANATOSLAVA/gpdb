package db

import (
	"fmt"
)

var _ SQLQuery = (*DropTableQuery)(nil)

// DropTableQuery represents a DROP TABLE query.
type DropTableQuery struct {
	table    *TableExpression
	external bool
}

// NewDropTableQuery creates DropTableQuery
func NewDropTableQuery(table *TableExpression, external bool) *DropTableQuery {
	return &DropTableQuery{table: table, external: external}
}

// Construct constructs the query
func (q *DropTableQuery) Construct() string {
	external := ""
	if q.external {
		external = "EXTERNAL"
	}
	return fmt.Sprintf("DROP %s TABLE IF EXISTS %s", external, q.table)
}

// IsDDL returns whether query is DDL, so no EXPLAIN is needed
func (q *DropTableQuery) IsDDL() bool {
	return true
}
