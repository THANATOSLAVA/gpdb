package executor

// NewInsertExecutor creates InsertExecutor instance.
// extparam: external table, target table, db connection.
// targetColumns: target column name, usually all columns of target table.
// extColumns: external table column names, with mapping applied.
// filter: filter rows in insert temp stage.
func NewInsertExecutor(dst, src *TableExpression, mapping Mapping, filter string) (*SimpleExecutor, error) {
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
	return NewSimpleExecutor(e), nil
}
