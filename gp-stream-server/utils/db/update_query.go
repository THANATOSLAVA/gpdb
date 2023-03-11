package db

import (
	"fmt"
	"strings"
)

var _ SQLQuery = (*UpdateQuery)(nil)
var _ SQLQuery = (*SimpleUpdateQuery)(nil)

// UpdateQuery represents UPDATE SQL query
type UpdateQuery struct {
	target    *TableExpression
	src       Expression
	set       []string
	match     []string
	mapping   map[string]string
	condition string
}

// NewUpdateQuery creates UpdateQuery
// UPDATE tbl FROM () ext SET col = ext.col WHERE ...
func NewUpdateQuery(target *TableExpression, src Expression, set, match []string, condition string) *UpdateQuery {
	mapping := map[string]string{}
	for _, s := range set {
		mapping[s] = s
	}
	for _, s := range match {
		mapping[s] = s
	}
	return &UpdateQuery{
		target:    target,
		src:       src,
		set:       set,
		mapping:   mapping,
		match:     match,
		condition: condition,
	}
}

// Construct constructs the query
func (uq *UpdateQuery) Construct() string {
	updateSub := make([]Expression, len(uq.set))
	for i, s := range uq.set {
		expr := SimpleExpression(uq.mapping[s])
		right := NewPrefixNameExpression(expr, "ext")
		updateSub[i] = NewEqualExpression(NameExpression(s), right)
	}
	updateQuery := JoinExpressions(updateSub, ",")

	matchSub := make([]Expression, len(uq.match))
	for i, s := range uq.match {
		left := NewPrefixNameExpression(NameExpression(s), "into_table")
		expr := SimpleExpression(uq.mapping[s])
		right := NewPrefixNameExpression(expr, "ext")
		matchSub[i] = NewEqualExpression(left, right)
	}
	matchQuery := JoinExpressions(matchSub, " AND ")

	query := fmt.Sprintf("UPDATE %s AS into_table SET %s FROM %s AS ext WHERE %s",
		uq.target, updateQuery, uq.src, matchQuery)

	cond := strings.TrimSpace(uq.condition)
	if len(cond) > 0 {
		query += fmt.Sprintf(" AND (%s)", cond)
	}
	return query
}

// IsDDL returns whether query is DDL, so no EXPLAIN is needed
func (uq *UpdateQuery) IsDDL() bool {
	return false
}

// SimpleUpdateQuery represents UPDATE query for single table without join
type SimpleUpdateQuery struct {
	target *TableExpression
	set    []Expression
	expr   []Expression
}

func NewSimpleUpdateQuery(target *TableExpression, set []Expression, expr []Expression) *SimpleUpdateQuery {
	return &SimpleUpdateQuery{
		target: target,
		set:    set,
		expr:   expr,
	}
}

func (uq *SimpleUpdateQuery) Construct() string {
	setExpressions := make([]Expression, len(uq.set))
	for i, s := range uq.set {
		setExpressions[i] = NewEqualExpression(s, uq.expr[i])
	}
	return fmt.Sprintf("UPDATE %s SET %s", uq.target, JoinExpressions(setExpressions, ", "))
}

func (uq *SimpleUpdateQuery) IsDDL() bool {
	return false
}
