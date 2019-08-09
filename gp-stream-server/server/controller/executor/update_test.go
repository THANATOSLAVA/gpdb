package executor

import (
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/utils/db"
)

func BuildUpdateExecutor(table, extTable string, match []string, update []string, condition string, conn db.GPDBConnection) *UpdateExecutorImpl {
	return &UpdateExecutorImpl{
		table:     table,
		extTable:  extTable,
		match:     match,
		update:    update,
		condition: condition,
		conn:      conn,
	}
}

// FIXME: Enable these tests after update query is fixed
var _ = PDescribe("UpdateExecutor test suite", func() {
	Describe("Test generateUpdateSQL functions", func() {
		It("Single match column, single update column", func() {
			ex := BuildUpdateExecutor(`"table"`, `"public"."exttable"`, []string{"m"}, []string{"u"}, "", nil)
			q := ex.generateUpdateSQL()
			Expect(q).Should(Equal(`UPDATE "table" AS into_table SET "u" = ext."u" FROM "public"."exttable" ext WHERE into_table."m" = ext."m"`))
		})

		It("Multiple match columns, multiple update columns", func() {
			ex := BuildUpdateExecutor(`"table"`, `"public"."exttable"`, []string{"m1", "m2"}, []string{"u1", "u2"}, "", nil)
			q := ex.generateUpdateSQL()
			Expect(q).Should(Equal(`UPDATE "table" AS into_table SET "u1" = ext."u1","u2" = ext."u2" FROM "public"."exttable" ext WHERE into_table."m1" = ext."m1" AND into_table."m2" = ext."m2"`))
		})

		It("With condition", func() {
			ex := BuildUpdateExecutor(`"table"`, `"public"."exttable"`, []string{"m"}, []string{"u"}, "1 = 1", nil)
			q := ex.generateUpdateSQL()
			Expect(q).Should(Equal(`UPDATE "table" AS into_table SET "u" = ext."u" FROM "public"."exttable" ext WHERE into_table."m" = ext."m" AND (1 = 1)`))
		})

		It("Special char in table name, columns", func() {
			ex := BuildUpdateExecutor(`"ta""ble"`, `"public"."exttable"`, []string{"m\""}, []string{"\"u"}, "", nil)
			q := ex.generateUpdateSQL()
			Expect(q).Should(Equal(`UPDATE "ta""ble" AS into_table SET """u" = ext."""u" FROM "public"."exttable" ext WHERE into_table."m""" = ext."m"""`))
		})
	})
})
