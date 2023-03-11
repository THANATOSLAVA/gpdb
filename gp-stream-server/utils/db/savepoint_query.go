package db

import (
	"fmt"
)

var _ SQLQuery = (*SavepointQuery)(nil)
var _ SQLQuery = (*RollbackQuery)(nil)

// SavepointQuery represents a savepoint SQL query.
type SavepointQuery struct {
	savepoint string
}

// NewSavepointQuery creates SavepointQuery
func NewSavepointQuery(savepoint string) *SavepointQuery {
	return &SavepointQuery{savepoint: savepoint}
}

// Construct constructs the query
func (q *SavepointQuery) Construct() string {
	return fmt.Sprintf("SAVEPOINT %s", q.savepoint)
}

// IsDDL returns whether query is DDL, so no EXPLAIN is needed
func (q *SavepointQuery) IsDDL() bool {
	return false
}

// Rollback returns the rollback query correspond to this SavepointQuery
func (q *SavepointQuery) Rollback() *RollbackQuery {
	return &RollbackQuery{savepoint: q.savepoint}
}

// RollbackQuery represents a rollback SQL query.
type RollbackQuery struct {
	savepoint string
}

// Construct constructs the query
func (q *RollbackQuery) Construct() string {
	return fmt.Sprintf("ROLLBACK TO SAVEPOINT %s", q.savepoint)
}

// IsDDL returns whether query is DDL, so no EXPLAIN is needed
func (q *RollbackQuery) IsDDL() bool {
	return false
}
