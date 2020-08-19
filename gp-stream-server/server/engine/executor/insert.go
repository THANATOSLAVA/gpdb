package executor

import (
	"database/sql"

	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/utils/db"
)

// NewInsertExecutor creates InsertExecutor instance.
// extparam: external table, target table, db connection.
// targetColumns: target column name, usually all columns of target table.
// extColumns: external table column names, with mapping applied.
// filter: filter rows in insert temp stage.
func NewInsertExecutor(conn db.GPDBConnection, dst, src *TableExpression, mapping Mapping, filter string) (*InsertExecutor, error) {
	var conditions []Expression
	if filter != "" {
		conditions = append(conditions, SimpleExpression(filter))
	}
	var names []Expression
	var exprs []Expression
	if len(mapping) > 0 {
		names = make([]Expression, 0, len(mapping))
		exprs = make([]Expression, 0, len(mapping))
		for name, expr := range mapping {
			names = append(names, SimpleExpression(name))
			exprs = append(exprs, SimpleExpression(expr))
		}
	}

	s := NewSelectQueryFromTable(exprs, src, conditions)
	e := NewInsertQuery(dst, names, s)
	return &InsertExecutor{
		conn:     conn,
		steps:    []sqlQuery{e},
		affected: []int64{0},
	}, nil
}

// InsertExecutor implements InsertExecutor
type InsertExecutor struct {
	conn     db.GPDBConnection
	steps    []sqlQuery
	affected []int64
}

// Check simulates execution SQL and check for syntax error.
func (ex *InsertExecutor) Check() error {
	for _, step := range ex.steps {
		q := "EXPLAIN " + step.construct()
		gpss.Glogger.Debugln("SQL syntax check:", q)
		_, err := ex.conn.Exec(q)

		if err != nil {
			return err
		}
	}

	return nil
}

// Exec starts insert execution.
func (ex *InsertExecutor) Exec() (sql.Result, error) {
	for i, step := range ex.steps {
		sql := step.construct()
		result, err := ex.conn.Exec(sql)
		if err != nil {
			return nil, err
		}
		ex.affected[i], _ = result.RowsAffected()
	}
	return execResult(ex.affected[0]), nil
}
