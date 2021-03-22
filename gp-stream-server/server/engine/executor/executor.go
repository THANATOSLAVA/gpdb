package executor

import (
	"database/sql"

	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/utils/db"
)

// Mapping is map for column name to expression
type Mapping map[string]string

// Append add simple column names to the map
func (m Mapping) Append(names []string) {
	for _, name := range names {
		if _, ok := m[name]; !ok {
			m[name] = name
		}
	}
}

// Pairs returns the name and expression pairs
func (m Mapping) Pairs() (names []string, exprs []string) {
	names = make([]string, 0, len(m))
	exprs = make([]string, 0, len(m))
	for name, expr := range m {
		names = append(names, name)
		exprs = append(exprs, expr)
	}
	return
}

// Names returns names
func (m Mapping) Names() []string {
	names := make([]string, 0, len(m))
	for n := range m {
		names = append(names, n)
	}
	return names
}

// Exprs returns expressions
func (m Mapping) Exprs() []Expression {
	exprs := make([]Expression, 0, len(m))
	for _, expr := range m {
		exprs = append(exprs, SimpleExpression(expr))
	}
	return exprs
}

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
