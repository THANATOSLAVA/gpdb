package executor

// NewRecoveryExecutor creates a executor for the recovery stage when
// auto recover is enabled. After backup stage, backup table contains
// all staging table rows, with a column for expression error.
// Clear the staging table, and then insert rows without expression error.
// Delete those rows from backup table at the same time.
// As a result, staging table contains "clean" rows, while "dirty" rows in
// backup table.
func NewRecoveryExecutor(stage, backup *TableExpression, columns []Expression, validCondition Expression) (*SimpleExecutor, error) {
	q1 := NewTruncateQuery(stage)
	conds := []Expression{validCondition}

	s := NewSelectQueryFromTable(columns, backup, conds)
	q2 := NewInsertQuery(stage, nil, s)
	q3 := NewDeleteQuery(backup, conds)
	return NewSimpleExecutor(q1, q2, q3), nil
}
