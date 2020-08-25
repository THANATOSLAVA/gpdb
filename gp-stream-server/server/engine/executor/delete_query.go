package executor

import "fmt"

// DeleteQuery represents a DELETE FROM SQL query
type DeleteQuery struct {
	target     Expression
	using      Expression
	conditions []Expression
}

// NewDeleteQuery creates DeleteQuery
// DELETE FROM tbl USING () tmp WHERE ...
func NewDeleteQuery(target *AliasExpression, using *SelectQueryWithAlias, conditions []Expression) *DeleteQuery {
	return &DeleteQuery{
		target:     target,
		using:      using,
		conditions: conditions,
	}
}

// Construct constructs the query
func (dq *DeleteQuery) Construct() string {
	conditions := JoinExpressions(dq.conditions, " AND ")
	return fmt.Sprintf("DELETE FROM %s USING %s WHERE %s",
		dq.target, dq.using, conditions)
}

// IsDDL returns whether query is DDL, so no EXPLAIN is needed
func (dq *DeleteQuery) IsDDL() bool {
	return false
}
