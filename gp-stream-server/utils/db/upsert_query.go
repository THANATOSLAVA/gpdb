package db

import (
	"fmt"
	"strings"
)

// UpsertQuery represents UPSERT SQL query
type UpsertQuery struct {
	into       *TableExpression
	columns    []Expression
	from       *SelectQuery
	set        []string
	mapping    map[string]string
	constraint []string
}

// NewUpsertQuery creates UpsertQuery
// INSERT INTO tbl SELECT * FROM tbl_tmp ON CONFLICT (a) DO UPDATE SET b = EXCLUDED.b;
func NewUpsertQuery(into *TableExpression, columns []Expression, from *SelectQuery, set []string, constraint []string) *UpsertQuery {
	mapping := map[string]string{}
	for _, s := range set {
		mapping[s] = s
	}
	return &UpsertQuery{
		into:       into,
		columns:    columns,
		from:       from,
		set:        set,
		mapping:    mapping,
		constraint: constraint,
	}
}

// Construct constructs the query
func (uq *UpsertQuery) Construct() string {
	var q string
	if len(uq.columns) == 0 {
		q = fmt.Sprintf("INSERT INTO %s %s", uq.into, uq.from.Construct())
	} else {
		col := JoinExpressions(uq.columns, ",")
		q = fmt.Sprintf("INSERT INTO %s(%s) %s", uq.into, col, uq.from.Construct())
	}
	if len(uq.constraint) > 0 {
		q += fmt.Sprintf(" ON CONFLICT (%s)", strings.Join(uq.constraint, ", "))
	}
	updateSub := make([]Expression, len(uq.set))
	for i, s := range uq.set {
		expr := SimpleExpression(uq.mapping[s])
		right := NewPrefixNameExpression(expr, "EXCLUDED")
		updateSub[i] = NewEqualExpression(NameExpression(s), right)
	}
	updateQuery := JoinExpressions(updateSub, ",")
	if uq.set != nil {
		q += fmt.Sprintf(" DO UPDATE SET %s", updateQuery)
	}
	return q
}

// IsDDL returns whether query is DDL, so no EXPLAIN is needed
func (uq *UpsertQuery) IsDDL() bool {
	return false
}
