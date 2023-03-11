package db

import "fmt"

var _ SQLQuery = (*InsertQuery)(nil)

// InsertQuery represents a INSERT INTO SQL query.
type InsertQuery struct {
	into      *TableExpression
	columns   []Expression
	from      *SelectQuery
	condition *SimpleExpression
}

// NewInsertQuery creates InsertQuery
// INSERT INTO tbl(...) ...
func NewInsertQuery(into *TableExpression, columns []Expression, from *SelectQuery) *InsertQuery {
	return &InsertQuery{
		into:    into,
		columns: columns,
		from:    from,
	}
}

// Construct constructs the query
func (ic *InsertQuery) Construct() string {
	var q string
	if len(ic.columns) == 0 {
		q = fmt.Sprintf("INSERT INTO %s %s", ic.into, ic.from.Construct())
	} else {
		col := JoinExpressions(ic.columns, ",")
		q = fmt.Sprintf("INSERT INTO %s(%s) %s", ic.into, col, ic.from.Construct())
	}
	if ic.condition != nil {
		q += fmt.Sprintf("WHERE (%s)", ic.condition)
	}
	return q
}

// IsDDL returns whether query is DDL, so no EXPLAIN is needed
func (ic *InsertQuery) IsDDL() bool {
	return false
}
