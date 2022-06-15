package executor

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestIsSubmitted(t *testing.T) {

	dst := NewTableExpression("public", "dsttable")
	src := NewTableExpression("public", "srctable")
	udf := NewTableExpression("public", "udftable")

	exprErrorColumn := "error_expression"
	columns := []string{"c1", "c2"}

	sql := UpdateBackupHistory(dst, src, udf, exprErrorColumn, columns)
	sqlstr := sql.Construct()

	assert.Equal(t, sqlstr, "UPDATE \"public\".\"dsttable\" SET error_expression = \"public\".\"udftable\"(ROW(c1,c2)::\"srctable\")")

}
