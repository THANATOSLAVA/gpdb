package ssl_test

import (
	"context"
	"fmt"
	"os"
	"strings"

	. "github.com/onsi/ginkgo"
	"github.com/onsi/ginkgo/extensions/table"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/cmd/e2e/testutil"
	"github.com/pivotal/gp-stream-server/parse"
)

func writeDataToFile(filepath string, messages []string) {
	f, err := os.Create(filepath)
	Expect(err).To(BeNil())
	defer f.Close()
	lines := len(messages) - 1

	for i := 0; i < lines; i++ {
		fmt.Fprintln(f, messages[i])
	}
	// Write last line without newline to avoid null records.
	fmt.Fprint(f, messages[lines])
}

var _ = Describe("libpq ssl conneciton test", func() {
	It("default mode is prefer", func() {
		var ssl []string
		err := testdb.Select(&ssl, "SHOW ssl")
		Expect(err).To(BeNil())
		Expect(len(ssl)).To(Equal(1))
		Expect(ssl[0]).To(Equal("on"))
	})
})

var _ = Describe("kafkloader end to end integration tests", func() {
	Describe("file load end_to_end runs successfully", func() {
		BeforeEach(func() {
			testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_1_column_text;")
			testutil.DropExternalTables(testdb)
		})

		table.DescribeTable("load 1000 lines from file into database", func(configFile string) {
			testutil.AssertQueryRuns(testdb, "CREATE TABLE tbl_1_column_text(c1 TEXT);")
			numLines := 1000
			messages := make([]string, numLines)
			for i := 0; i < numLines; i++ {
				messages[i] = fmt.Sprintf("message %d", i)
			}
			path := testutil.GetTestDataPath(configFile)
			config, err := parse.OmniParseFileToJobConfig(path, nil)
			Expect(err).To(BeNil())
			filepath := config.File.Source.GetFilePath()
			writeDataToFile(filepath, messages)
			out, err := testutil.GpsscliLoad(context.Background(), path)
			Expect(err).To(BeNil(), string(out))

			result := make([]int, 0)
			err = testdb.Select(&result, "SELECT count(*) from tbl_1_column_text;")
			Expect(err).To(BeNil())
			Expect(result[0]).To(Equal(numLines))
			Expect(findGpfdistsExternalTable()).To(BeTrue())

		},
			table.Entry("simple correct", "simple_correct_file.yml"),
			table.Entry("simple correct V3", "v3_simple_correct_file.yml"),
		)

	})
})

func findGpfdistsExternalTable() (bool, error) {
	tables := make([]string, 0)
	sql := `SELECT unnest(e.urilocation) AS urilocation
	FROM pg_class c, pg_exttable e, pg_namespace n 
	WHERE c.oid = e.reloid 
	AND c.relnamespace = n.oid 
	AND c.relname LIKE 'gpfileloadext_%%'`
	err := testdb.Select(&tables, sql)
	if err != nil {
		return false, err
	}
	for _, l := range tables {
		if strings.HasPrefix(l, "gpfdists://") {
			return true, nil
		}
	}
	return false, nil
}
