package ssl_test

import (
	"context"
	"fmt"
	"os"
	"strings"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/cmd/e2e/testutil"
	"github.com/pivotal/gp-stream-server/common/jobconfig"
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

var _ = Describe("kafkloader end to end integration tests", func() {
	Describe("file load end_to_end runs successfully", func() {
		BeforeEach(func() {
			testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_1_column_text;")
			testutil.DropExternalTables(testdb)
		})

		It("load 1000 lines from file into database", func() {
			testutil.AssertQueryRuns(testdb, "CREATE TABLE tbl_1_column_text(c1 TEXT);")

			numLines := 1000
			messages := make([]string, numLines)
			for i := 0; i < numLines; i++ {
				messages[i] = fmt.Sprintf("message %d", i)
			}
			configFile := testutil.GetTestDataPath("simple_correct_file.yml")
			config, err := jobconfig.ParseConfig(configFile)
			Expect(err).To(BeNil())
			filepath := config.File.Source.GetFilePath()
			writeDataToFile(filepath, messages)
			_, err = testutil.GpsscliLoad(context.Background(), configFile)
			Expect(err).To(BeNil())

			result := make([]int, 0)
			err = testdb.Select(&result, "SELECT count(*) from tbl_1_column_text;")
			Expect(err).To(BeNil())
			Expect(result[0]).To(Equal(numLines))

			Expect(findGpfdistsExternalTable()).To(BeTrue())
		})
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
