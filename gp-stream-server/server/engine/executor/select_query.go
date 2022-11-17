package executor

import "fmt"

type joinSubExpression struct {
	joinType string
	table    *TableExpression
	on       []Expression
}

func newJoinSubExpression(joinType string, table *TableExpression, on []Expression) *joinSubExpression {
	return &joinSubExpression{
		joinType: joinType,
		table:    table,
		on:       on,
	}
}

func (je *joinSubExpression) String() string {
	on := JoinExpressions(je.on, " AND ")
	return fmt.Sprintf(" %s JOIN %s ON %s", je.joinType, je.table, on)
}

// SelectQueryWithAlias represents a subquery with an alias
// (SELECT ...) AS alias
type SelectQueryWithAlias struct {
	q     *SelectQuery
	alias string
}

func (sqa *SelectQueryWithAlias) String() string {
	return fmt.Sprintf("(%s) AS %s", sqa.q.Construct(), sqa.alias)
}

// SelectQuery represents a SELECT SQL query
type SelectQuery struct {
	emptyProjection string
	columns         []Expression
	fromExpr        Expression
	conditions      []Expression
	join            *joinSubExpression
}

// NewSelectQueryFromTable creates SelectQuery directly from table
// SELECT ... FROM table
func NewSelectQueryFromTable(columns []Expression, from *TableExpression, conditions []Expression) *SelectQuery {
	return &SelectQuery{
		columns:    columns,
		fromExpr:   from,
		conditions: conditions,
	}
}

// NewSelectJoinQueryFromTable creates SelectQuery with join clause
// SELECT ... FROM tbl1 JOIN tbl2 ON ... WHERE ...
func NewSelectJoinQueryFromTable(columns []Expression, from *TableExpression, join *joinSubExpression, conditions []Expression) *SelectQuery {
	return &SelectQuery{
		columns:    columns,
		fromExpr:   from,
		conditions: conditions,
		join:       join,
	}
}

// NewSelectQueryFromSubQuery creates SelectQuery from another SelectQuery
// SELECT .. FROM (SELECT ...) alias
func NewSelectQueryFromSubQuery(columns []Expression, from *SelectQueryWithAlias, conditions ...Expression) *SelectQuery {
	return &SelectQuery{
		columns:    columns,
		fromExpr:   from,
		conditions: conditions,
	}
}

func (sc *SelectQuery) withAlias(alias string) *SelectQueryWithAlias {
	return &SelectQueryWithAlias{
		q:     sc,
		alias: alias,
	}
}

func (sc *SelectQuery) Construct() string {
	projection := "*"
	if sc.emptyProjection != "" {
		projection = sc.emptyProjection
	}
	if len(sc.columns) > 0 {
		projection = JoinExpressions(sc.columns, ",")
	}
	q := fmt.Sprintf("SELECT %s FROM %s", projection, sc.fromExpr)
	if sc.join != nil {
		q += sc.join.String()
	}

	if len(sc.conditions) > 0 {
		q += " WHERE " + JoinExpressions(sc.conditions, " AND ")
	}
	return q
}

// IsDDL returns whether query is DDL, so no EXPLAIN is needed
func (sc *SelectQuery) IsDDL() bool {
	return false
}

// SimpleSelectQuery is a select query without table, usually constant.
type SimpleSelectQuery struct {
	columns []Expression
}

// NewSimpleSelectQuery creates SimpleSelectQuery
func NewSimpleSelectQuery(columns []Expression) *SimpleSelectQuery {
	return &SimpleSelectQuery{
		columns: columns,
	}
}

func (ssq *SimpleSelectQuery) Construct() string {
	projection := "*"
	if len(ssq.columns) > 0 {
		projection = JoinExpressions(ssq.columns, ",")
	}
	return "SELECT " + projection
}
