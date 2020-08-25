package executor

import "fmt"

// CreateTableQuery represents a CREATE TEMP TABLE query.
type CreateTableQuery struct {
	table *TableExpression
	like  *TableExpression
	temp  bool
}

// NewCreateTableQuery creates CreateTableQuery
func NewCreateTableQuery(table *TableExpression, like *TableExpression, temp bool) *CreateTableQuery {
	return &CreateTableQuery{
		table: table,
		like:  like,
		temp:  temp,
	}
}

// Construct constructs the query
func (tq *CreateTableQuery) Construct() string {
	var tmp string
	if tq.temp {
		tmp = "TEMP"
	}
	return fmt.Sprintf("CREATE %s TABLE %s(LIKE %s)", tmp, tq.table, tq.like)
}

// IsDDL returns whether query is DDL, so no EXPLAIN is needed
func (tq *CreateTableQuery) IsDDL() bool {
	return true
}
