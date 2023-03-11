package db

import "fmt"

var _ SQLQuery = (*SelectQuery)(nil)
var _ SQLQuery = (*SimpleSelectQuery)(nil)

type joinSubExpression struct {
	joinType string
	table    *TableExpression
	on       []Expression
}

func NewJoinSubExpression(joinType string, table *TableExpression, on []Expression) *joinSubExpression {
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
	Query *SelectQuery
	Alias string
}

func (sqa *SelectQueryWithAlias) String() string {
	return fmt.Sprintf("(%s) AS %s", sqa.Query.Construct(), sqa.Alias)
}

// SelectQuery represents a SELECT SQL query
type SelectQuery struct {
	EmptyProjection string
	Columns         []Expression
	FromExpr        Expression
	Conditions      []Expression
	Join            *joinSubExpression
}

// NewSelectQueryFromTable creates SelectQuery directly from table
// SELECT ... FROM table
func NewSelectQueryFromTable(columns []Expression, from *TableExpression, conditions []Expression) *SelectQuery {
	return &SelectQuery{
		Columns:    columns,
		FromExpr:   from,
		Conditions: conditions,
	}
}

// NewSelectJoinQueryFromTable creates SelectQuery with join clause
// SELECT ... FROM tbl1 JOIN tbl2 ON ... WHERE ...
func NewSelectJoinQueryFromTable(columns []Expression, from *TableExpression, join *joinSubExpression, conditions []Expression) *SelectQuery {
	return &SelectQuery{
		Columns:    columns,
		FromExpr:   from,
		Conditions: conditions,
		Join:       join,
	}
}

// NewSelectQueryFromSubQuery creates SelectQuery from another SelectQuery
// SELECT .. FROM (SELECT ...) alias
func NewSelectQueryFromSubQuery(columns []Expression, from *SelectQueryWithAlias, conditions ...Expression) *SelectQuery {
	return &SelectQuery{
		Columns:    columns,
		FromExpr:   from,
		Conditions: conditions,
	}
}

func (sc *SelectQuery) WithAlias(alias string) *SelectQueryWithAlias {
	return &SelectQueryWithAlias{
		Query: sc,
		Alias: alias,
	}
}

func (sc *SelectQuery) Construct() string {
	projection := "*"
	if sc.EmptyProjection != "" {
		projection = sc.EmptyProjection
	}
	if len(sc.Columns) > 0 {
		projection = JoinExpressions(sc.Columns, ",")
	}
	q := fmt.Sprintf("SELECT %s FROM %s", projection, sc.FromExpr)
	if sc.Join != nil {
		q += sc.Join.String()
	}

	if len(sc.Conditions) > 0 {
		q += " WHERE " + JoinExpressions(sc.Conditions, " AND ")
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

func (ssq *SimpleSelectQuery) Construct() string {
	projection := "*"
	if len(ssq.columns) > 0 {
		projection = JoinExpressions(ssq.columns, ",")
	}
	return "SELECT " + projection
}

func (ssq *SimpleSelectQuery) IsDDL() bool {
	return false
}

// NewSimpleSelectQuery creates SimpleSelectQuery
func NewSimpleSelectQuery(columns []Expression) *SimpleSelectQuery {
	return &SimpleSelectQuery{
		columns: columns,
	}
}
