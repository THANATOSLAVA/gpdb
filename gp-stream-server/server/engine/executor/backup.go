package executor

import (
	"fmt"
	"strings"

	"github.com/pivotal/gp-stream-server/utils/db"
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
func CreateExpressionTestUDF(name *db.TableExpression, table *db.TableExpression, mapping Mapping, gpdbVersion int) string {
	expressions := db.JoinExpressions(mapping.ToSourceExpressions(false, false), ",")
	if gpdbVersion < 6 {
		return fmt.Sprintf(udfTemplateForGPDB5, name.String(), table, expressions)
	}
	return fmt.Sprintf(udfTemplateForGPDB6, name.String(), table, expressions)
}

// ExpressionUDFCall returns the expression to call udf with external table row
func ExpressionUDFCall(udf *db.TableExpression, table db.Expression) db.SimpleExpression {
	return db.SimpleExpression(fmt.Sprintf("%s(ROW(%s.*)::%s)", udf, table, table))
}

// NewBackupExecutor creates an executor to insert all data from staging table into backup table,
// with expression calculated and error column filled.
func NewBackupExecutor(dst, src *db.TableExpression, udf *db.TableExpression, columns []string) (*SimpleExecutor, error) {
	udfexpr := ExpressionUDFCall(udf, src.GetName())

	selectColumns := make([]db.Expression, 0, 3)
	insertColumns := make([]db.Expression, 0, len(columns)+2)
	for _, col := range columns {
		if col == EXPRESSION_ERROR_COLUMN || col == TIMESTAMP_COLUMN {
			continue
		}
		insertColumns = append(insertColumns, db.SimpleExpression(col))
	}
	selectColumns = append(selectColumns, db.SimpleExpression("*"))
	selectColumns = append(selectColumns, db.SimpleExpression("now()")) //for save_timestamp
	selectColumns = append(selectColumns, udfexpr)                      //for gpss_expression_error

	insertColumns = append(insertColumns, db.SimpleExpression(TIMESTAMP_COLUMN))
	insertColumns = append(insertColumns, db.SimpleExpression(EXPRESSION_ERROR_COLUMN))

	s := db.NewSelectQueryFromTable(selectColumns, src, nil)
	e := db.NewInsertQuery(dst, insertColumns, s)
	return NewSimpleExecutor(e), nil
}

// UpdateBackupHistory constructs the query to update the value of gpss_expression_error of backup table's
// history data
func UpdateBackupHistory(dst, src *db.TableExpression, udf *db.TableExpression, exprErrorColumn string,
	columns []string) *db.SimpleUpdateQuery {
	expr := fmt.Sprintf("%s(ROW(%s)::%s)", udf, strings.Join(columns, ","), src.GetName().String())
	return db.NewSimpleUpdateQuery(dst, []db.Expression{db.SimpleExpression(exprErrorColumn)},
		[]db.Expression{db.SimpleExpression(expr)})
}
