package executor

import (
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
)

var _ = Describe("UpdateExecutor test suite", func() {
	Describe("Test generateUpdateSQL functions", func() {
		It("Single match column, single update column", func() {
			q := generateUpdateSQL(`"table"`, `"public"."exttable"`, []string{"m"}, []string{"u"}, "")
			Expect(q).Should(Equal(`UPDATE "table" AS into_table SET "u" = ext."u" FROM "public"."exttable" ext WHERE into_table."m" = ext."m"`))
		})

		It("Multiple match columns, multiple update columns", func() {
			q := generateUpdateSQL(`"table"`, `"public"."exttable"`, []string{"m1", "m2"}, []string{"u1", "u2"}, "")
			Expect(q).Should(Equal(`UPDATE "table" AS into_table SET "u1" = ext."u1","u2" = ext."u2" FROM "public"."exttable" ext WHERE into_table."m1" = ext."m1" AND into_table."m2" = ext."m2"`))
		})

		It("With condition", func() {
			q := generateUpdateSQL(`"table"`, `"public"."exttable"`, []string{"m"}, []string{"u"}, "1 = 1")
			Expect(q).Should(Equal(`UPDATE "table" AS into_table SET "u" = ext."u" FROM "public"."exttable" ext WHERE into_table."m" = ext."m" AND (1 = 1)`))
		})

		It("Special char in table name, columns", func() {
			q := generateUpdateSQL(`"ta""ble"`, `"public"."exttable"`, []string{"m\""}, []string{"\"u"}, "")
			Expect(q).Should(Equal(`UPDATE "ta""ble" AS into_table SET """u" = ext."""u" FROM "public"."exttable" ext WHERE into_table."m""" = ext."m"""`))
		})
	})
})
