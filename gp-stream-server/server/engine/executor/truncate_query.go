package executor

import "fmt"

// TruncateQuery represents a TRUNCATE SQL query
type TruncateQuery struct {
	table *TableExpression
}

// NewTruncateQuery creates TruncateQuery
func NewTruncateQuery(table *TableExpression) *TruncateQuery {
	return &TruncateQuery{
		table: table,
	}
}

func (tq *TruncateQuery) construct() string {
	return fmt.Sprintf("TRUNCATE TABLE %s", tq.table)
}

func (tq *TruncateQuery) isDDL() bool {
	return true
}
