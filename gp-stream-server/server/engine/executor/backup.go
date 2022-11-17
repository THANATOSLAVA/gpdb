package executor

import (
	"fmt"
	"strings"
)

const (
	TIMESTAMP_COLUMN = "gpss_save_timestamp"

	EXPRESSION_ERROR_COLUMN = "gpss_expression_error"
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

// gpdb5 doesn't support arg name, so we must use $1 here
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
	expressions := JoinExpressions(mapping.ToSourceColumnExpressions(false), ",")
	if gpdbVersion < 6 {
		return fmt.Sprintf(udfTemplateForGPDB5, name, table, expressions)
	}
	return fmt.Sprintf(udfTemplateForGPDB6, name, table, expressions)
}

// ExpressionUDFCall returns the expression to call udf with external table row
func ExpressionUDFCall(udf *TableExpression, table Expression) SimpleExpression {
	return SimpleExpression(fmt.Sprintf("%s(ROW(%s.*)::%s)", udf, table, table))
}

// NewBackupExecutor creates an executor to insert all data from staging table into backup table,
// with expression calculated and error column filled.
func NewBackupExecutor(dst, src *TableExpression, udf *TableExpression, columuns []string) (*SimpleExecutor, error) {
	udfexpr := ExpressionUDFCall(udf, src.name)

	selectColumns := make([]Expression, 0, 3)
	insertColumns := make([]Expression, 0, len(columuns)+2)
	for _, col := range columuns {
		if col == EXPRESSION_ERROR_COLUMN || col == TIMESTAMP_COLUMN {
			continue
		}
		insertColumns = append(insertColumns, SimpleExpression(col))
	}
	selectColumns = append(selectColumns, SimpleExpression("*"))
	selectColumns = append(selectColumns, SimpleExpression("now()")) //for save_timestamp
	selectColumns = append(selectColumns, udfexpr)                   //for gpss_expression_error

	insertColumns = append(insertColumns, SimpleExpression(TIMESTAMP_COLUMN))
	insertColumns = append(insertColumns, SimpleExpression(EXPRESSION_ERROR_COLUMN))

	s := NewSelectQueryFromTable(selectColumns, src, nil)
	e := NewInsertQuery(dst, insertColumns, s)

	return NewSimpleExecutor(e), nil
}

// NewBackupUpdateExecutor creates an executor similar to backup executor, but test existing rows in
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
