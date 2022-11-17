package executor

import (
	"database/sql"

	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/utils/db"
)

// Executor execute SQL queries
type Executor interface {
	Exec(conn db.GPDBConnection) (sql.Result, error)
	Check(conn db.GPDBConnection) error
}

// SimpleExecutor contains a sequence of sql commands and executes one by one.
type SimpleExecutor struct {
	steps    []SQLQuery
	affected []int64
}

func NewSimpleExecutor(steps ...SQLQuery) *SimpleExecutor {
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
		q := "EXPLAIN " + step.Construct()
		gpss.Glogger.Debugln("SQL syntax check:", q)
		_, err := conn.Exec(q)

		if err != nil {
			return err
		}
	}

	return nil
}

// Exec starts insert execution.
func (ex *SimpleExecutor) Exec(conn db.GPDBConnection) (sql.Result, error) {
	for i, step := range ex.steps {
		sql := step.Construct()
		result, err := conn.Exec(sql)
		if err != nil {
			return nil, err
		}
		ex.affected[i], _ = result.RowsAffected()
	}
	return execResult(ex.affected[0]), nil
}
