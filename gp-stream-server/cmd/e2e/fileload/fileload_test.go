package fileload_test

import (
	"context"
	"fmt"
	"io/ioutil"
	"os"
	"path"
	"time"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/cmd/e2e/testutil"
	"github.com/pivotal/gp-stream-server/common/jobconfig"
	utils "github.com/pivotal/gp-stream-server/kafkaload/end2end/test_utils"
	"github.com/pivotal/gp-stream-server/utils/testhelper"
)

func getTestDataPath(filename string) string {
	return path.Join("..", "testdata", filename)
}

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
	Describe("file load failed", func() {
		It("wrong database credential, start command fail", func() {
			ctx, canl := context.WithTimeout(totalCtx, 5*time.Minute)
			defer canl()
			configFile := getTestDataPath("end2end_file_load_wrong_db_credential.yml")
			flag := testutil.WithArgument(testutil.EmptyFlag(), configFile)
			flag = testutil.WithQeof(flag)
			_, err := loader.Load(ctx, flag)
			defer loader.Wait(ctx) // to free resources
			Expect(err).NotTo(BeNil())
			Expect(err.Error()).To(MatchRegexp(`no pg_hba.conf entry .* user "wrong"`))
		})
	})
	Describe("file load end_to_end runs successfully", func() {
		BeforeEach(func() {
			testhelper.AssertQueryRuns(utils.TestdbConn, "DROP TABLE IF EXISTS tbl_1_column_text;")
		})

		It("load 1000 lines from file into database", func() {
			testhelper.AssertQueryRuns(utils.TestdbConn, "CREATE TABLE tbl_1_column_text(c1 TEXT);")
			ctx, canl := context.WithTimeout(totalCtx, 5*time.Minute)
			defer canl()
			numLines := 1000
			messages := make([]string, numLines)
			for i := 0; i < numLines; i++ {
				messages[i] = fmt.Sprintf("message %d", i)
			}
			configFile := getTestDataPath("simple_correct_file.yml")
			fmt.Println(configFile)
			config, err := jobconfig.ParseConfig(configFile)
			Expect(err).To(BeNil())
			filepath := config.File.File.Source.GetFilePath()
			writeDataToFile(filepath, messages)
			flag := testutil.WithArgument(testutil.EmptyFlag(), configFile)
			flag = testutil.WithQeof(flag)
			_, err = loader.Load(ctx, flag)
			Expect(err).To(BeNil())
			err = loader.Wait(ctx)
			Expect(err).To(BeNil())
			result := make([]int, 0)
			utils.TestdbConn.Select(&result, "SELECT count(*) from tbl_1_column_text;")
			Expect(result[0]).To(Equal(numLines))
		})

		It("load 1000 lines 3 times from file into database", func() {
			testhelper.AssertQueryRuns(utils.TestdbConn, "CREATE TABLE tbl_1_column_text(c1 TEXT);")
			ctx, canl := context.WithTimeout(totalCtx, 5*time.Minute)
			defer canl()
			numLines := 1000
			messages := make([]string, numLines)
			for i := 0; i < numLines; i++ {
				messages[i] = fmt.Sprintf("message %d", i)
			}
			configFile := getTestDataPath("simple_correct_file.yml")
			config, err := jobconfig.ParseConfig(configFile)
			Expect(err).To(BeNil())
			filepath := config.File.File.Source.GetFilePath()
			writeDataToFile(filepath, messages)

			// load job
			flag := testutil.WithArgument(testutil.EmptyFlag(), configFile)
			flag = testutil.WithQeof(flag)
			_, err = loader.Load(ctx, flag)
			Expect(err).To(BeNil())
			err = loader.Wait(ctx)
			Expect(err).To(BeNil())
			_, err = loader.Load(ctx, flag)
			Expect(err).To(BeNil())
			err = loader.Wait(ctx)
			Expect(err).To(BeNil())
			_, err = loader.Load(ctx, flag)
			Expect(err).To(BeNil())
			err = loader.Wait(ctx)
			Expect(err).To(BeNil())

			// check results
			result := make([]int, 0)
			utils.TestdbConn.Select(&result, "SELECT count(*) from tbl_1_column_text;")
			Expect(result[0]).To(Equal(numLines * 3))
		})

	})
	Describe("file load complex load", func() {
		It("merge json format multiple rows from file into table, match columns with condition then update, otherwise insert with filter", func() {
			ctx, canl := context.WithTimeout(totalCtx, 5*time.Minute)
			defer canl()
			testhelper.AssertQueryRuns(utils.TestdbConn, "CREATE TABLE tbl_3_columns(a int, b text, c int);")
			testhelper.AssertQueryRuns(utils.TestdbConn, "INSERT INTO tbl_3_columns VALUES(1, 'aa', 2),(2, 'aa', 6);")
			// pre-generated test data using extension/avro_fmt/avro_dataconv, contains 4 json record
			// {"x": 1, "y": "aa", "z": 4}
			// {"x": 1, "y": "bb", "z": 3}
			// {"x": 10, "y": "bb", "z": 20}
			// {"x": 2, "y": "aa", "z": 5}
			datapath := getTestDataPath("end2end_file_merge_avro_cond_filter.avro")
			configFile := getTestDataPath("end2end_file_merge_avro_cond_filter.yml")
			config, err := jobconfig.ParseConfig(configFile)
			Expect(err).To(BeNil())

			data, err := ioutil.ReadFile(datapath)
			Expect(err).To(BeNil())
			err = ioutil.WriteFile(config.File.File.Source.GetFilePath(), data, 0666)
			Expect(err).To(BeNil())

			flag := testutil.WithArgument(testutil.EmptyFlag(), configFile)
			flag = testutil.WithQeof(flag)
			_, err = loader.Load(ctx, flag)
			Expect(err).To(BeNil())
			loader.Wait(ctx)

			result := make([]int, 0)
			utils.TestdbConn.Select(&result, "SELECT c from tbl_3_columns where a = 1 and b = 'aa';")
			//c is updated
			Expect(result[0]).To(Equal(4))
			result = result[:0]
			utils.TestdbConn.Select(&result, "SELECT c from tbl_3_columns where a = 1 and b = 'bb';")
			//inserted row
			Expect(result[0]).To(Equal(3))
			result = make([]int, 0)
			utils.TestdbConn.Select(&result, "SELECT c from tbl_3_columns where a = 10 and b = 'bb';")
			//not inserted, due to filter
			Expect(len(result)).To(Equal(0))
			result = result[:0]
			utils.TestdbConn.Select(&result, "SELECT c from tbl_3_columns where a = 2 and b = 'aa';")
			//update condition is not matched, so c has not been updated
			Expect(result[0]).To(Equal(6))
		})
	})
})
