package db

import (
	"strings"
)

var _ SQLQuery = (*UnionQuery)(nil)

// UnionQuery represents DDL query to union multi select query
type UnionQuery struct {
	expressions []Expression
}

// NewUnionQuery creates UnionQuery instance
func NewUnionQuery() *UnionQuery {
	return &UnionQuery{}
}

func (query *UnionQuery) Append(expression string) *UnionQuery {
	query.expressions = append(query.expressions, SimpleExpression(expression))
	return query
}

func (query *UnionQuery) AppendQuery(q SQLQuery) *UnionQuery {
	query.Append(q.Construct())
	return query
}

// Construct builds the DDL query
func (query *UnionQuery) Construct() string {
	expressions := query.expressions
	if len(expressions) == 0 {
		return ""
	}
	builder := strings.Builder{}
	builder.WriteString("(" + expressions[0].String() + ")")
	for i := 1; i < len(expressions); i++ {
		builder.WriteString(" UNION ALL (" + expressions[i].String() + ")")
	}
	return builder.String()
}

// IsDDL returns whether query is DDL, so no EXPLAIN is needed
func (query *UnionQuery) IsDDL() bool {
	return true
}
