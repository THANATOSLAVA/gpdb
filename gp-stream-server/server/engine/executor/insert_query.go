package executor

import "fmt"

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

func (ic *InsertQuery) construct() string {
	var q string
	if len(ic.columns) == 0 {
		q = fmt.Sprintf("INSERT INTO %s %s", ic.into, ic.from.construct())
	} else {
		col := JoinExpressions(ic.columns, ",")
		q = fmt.Sprintf("INSERT INTO %s(%s) %s", ic.into, col, ic.from.construct())
	}
	if ic.condition != nil {
		q += fmt.Sprintf("WHERE (%s)", ic.condition)
	}
	return q
}

func (ic *InsertQuery) isDDL() bool {
	return false
}
