package executor

import "github.com/pivotal/gp-stream-server/utils/db"

// NewRecoveryExecutor creates a executor for the recovery stage when
// auto recover is enabled. After backup stage, backup table contains
// all staging table rows, with a column for expression error.
// Clear the staging table, and then insert rows without expression error.
// Delete those rows from backup table at the same time.
// As a result, staging table contains "clean" rows, while "dirty" rows in
// backup table.
func NewRecoveryExecutor(stage, backup *db.TableExpression, columns []db.Expression, validCondition db.Expression) (*SimpleExecutor, error) {
	q1 := db.NewTruncateQuery(stage)
	conds := []db.Expression{validCondition}

	s := db.NewSelectQueryFromTable(columns, backup, conds)
	q2 := db.NewInsertQuery(stage, nil, s)
	q3 := db.NewDeleteQuery(backup, conds)
	return NewSimpleExecutor(q1, q2, q3), nil
}
