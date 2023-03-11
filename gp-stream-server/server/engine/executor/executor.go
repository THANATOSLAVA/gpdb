package executor

import (
	"database/sql"

	"github.com/pivotal/gp-stream-server/utils/db"
)

// Executor execute SQL queries
type Executor interface {
	Exec(conn db.GPDBConnection) (sql.Result, error)
	Check(conn db.GPDBConnection) error
}

// SimpleExecutor contains a sequence of sql commands and executes one by one.
type SimpleExecutor struct {
	steps    []db.SQLQuery
	affected []int64
}

func NewSimpleExecutor(steps ...db.SQLQuery) *SimpleExecutor {
	return &SimpleExecutor{
		steps:    steps,
		affected: make([]int64, len(steps)),
	}
}

// Check simulates execution SQL and check for syntax error.
func (ex *SimpleExecutor) Check(conn db.GPDBConnection) error {
	for _, step := range ex.steps {
		if step.IsDDL() {
			continue
		}
		if _, err := conn.ExplainSQLQuery(step); err != nil {
			return err
		}
	}
	return nil
}

// Exec starts insert execution.
func (ex *SimpleExecutor) Exec(conn db.GPDBConnection) (sql.Result, error) {
	for i, step := range ex.steps {
		if result, err := conn.ExecSQLQuery(step); err != nil {
			return nil, err
		} else {
			ex.affected[i], _ = result.RowsAffected()
		}
	}
	return execResult(ex.affected[0]), nil
}
