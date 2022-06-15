package executor

import (
	"fmt"
	"strings"
)

// Run the expressions in a UDF and catch error.
// On gpdb6, we can get the error message.
// On gpdb5, GET STACKED DIAGNOSTICS is not available.
const udfTemplateForGPDB6 = `
CREATE OR REPLACE FUNCTION %s(%s) RETURNS text AS $$
DECLARE
err_txt text;
result record;
BEGIN
SELECT %s FROM (SELECT $1.*) t INTO result;
RETURN NULL;
EXCEPTION WHEN OTHERS THEN
    GET STACKED DIAGNOSTICS err_txt = MESSAGE_TEXT;
    RETURN err_txt;
END;
$$ IMMUTABLE LANGUAGE plpgsql;
`

const udfTemplateForGPDB5 = `
CREATE OR REPLACE FUNCTION %s(%s) RETURNS text AS $$
DECLARE
result record;
BEGIN
SELECT %s FROM (SELECT $1.*) t INTO result;
RETURN NULL;
EXCEPTION WHEN OTHERS THEN
    RETURN 'expression error';
END;
$$ IMMUTABLE LANGUAGE plpgsql;
`

// CreateExpressionTestUDF returns the SQL needed to create the UDF for recovery.
func CreateExpressionTestUDF(name SimpleExpression, table *TableExpression, mapping Mapping, gpdbVersion int) string {
	exprs := JoinExpressions(mapping.Exprs(), ",")
	if gpdbVersion < 6 {
		return fmt.Sprintf(udfTemplateForGPDB5, name, table, exprs)
	}
	return fmt.Sprintf(udfTemplateForGPDB6, name, table, exprs)
}

// ExpressionUDFCall returns the expression to call udf with external table row
func ExpressionUDFCall(udf *TableExpression, table Expression) SimpleExpression {
	return SimpleExpression(fmt.Sprintf("%s(ROW(%s.*)::%s)", udf, table, table))
}

// NewBackupExecutor creates an executor to insert all data from staging table into backup table,
// with expression calculated and error column filled.
func NewBackupExecutor(dst, src *TableExpression, udf *TableExpression) (*SimpleExecutor, error) {
	udfexpr := ExpressionUDFCall(udf, src.name)
	s := NewSelectQueryFromTable([]Expression{
		SimpleExpression("*"),
		udfexpr,
	}, src, nil)
	e := NewInsertQuery(dst, nil, s)

	return NewSimpleExecutor(e), nil
}

// NewBackupExecutor creates an executor similar to backup executor, but test existing rows in
// backup table first.
func NewBackupUpdateExecutor(dst, src *TableExpression, udf *TableExpression, exprErrorColumn string,
	columns []string) (*SimpleExecutor, error) {
	expr := fmt.Sprintf("%s(ROW(%s)::%s)", udf, strings.Join(columns, ","), src.name)
	u := NewSimpleUpdateQuery(dst, []Expression{SimpleExpression(exprErrorColumn)},
		[]Expression{SimpleExpression(expr)})

	udfexpr := ExpressionUDFCall(udf, src.name)
	s := NewSelectQueryFromTable([]Expression{
		SimpleExpression("*"),
		udfexpr,
	}, src, nil)
	e := NewInsertQuery(dst, nil, s)

	return NewSimpleExecutor(u, e), nil
}

// UpdateBackupHistory constructs the query to update the value of gpss_expression_error of backup table's
// history data
func UpdateBackupHistory(dst, src *TableExpression, udf *TableExpression, exprErrorColumn string,
	columns []string) *SimpleUpdateQuery {
	expr := fmt.Sprintf("%s(ROW(%s)::%s)", udf, strings.Join(columns, ","), src.name)
	u := NewSimpleUpdateQuery(dst, []Expression{SimpleExpression(exprErrorColumn)},
		[]Expression{SimpleExpression(expr)})
	return u
}
