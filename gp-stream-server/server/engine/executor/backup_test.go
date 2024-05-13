package executor

import (
	"testing"

	"github.com/pivotal/gp-stream-server/utils/db"

	"github.com/stretchr/testify/assert"
)

func TestIsSubmitted(t *testing.T) {

	dst := db.NewTableExpression("public", "dsttable")
	src := db.NewTableExpression("public", "srctable")
	udf := db.NewTableExpression("public", "udftable")

	exprErrorColumn := "error_expression"
	columns := []string{"c1", "c2"}

	sql := UpdateBackupHistory(dst, src, udf, exprErrorColumn, columns)
	sqlstr := sql.Construct()

	assert.Equal(t, sqlstr, "UPDATE \"public\".\"dsttable\" SET error_expression = \"public\".\"udftable\"(ROW(c1,c2)::\"srctable\")")

}

func TestNewBackupExecutor(t *testing.T) {
	dst := db.NewTableExpression("public", "d1")
	src := db.NewTableExpression("public", "s1")
	udf := db.NewTableExpression("public", "f1")
	_, err := NewBackupExecutor(dst, src, udf, nil)
	assert.Equal(t, err, nil)
}
