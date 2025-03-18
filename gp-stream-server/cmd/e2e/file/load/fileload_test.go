package fileload_test

import (
	"bytes"
	"context"
	"crypto/md5"
	crand "crypto/rand"
	"encoding/binary"
	"encoding/csv"
	"encoding/hex"
	"fmt"
	"math/rand"
	"os"
	"os/exec"
	"path"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/pivotal/gp-stream-server/parse"

	. "github.com/onsi/ginkgo"
	"github.com/onsi/ginkgo/extensions/table"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/cmd/e2e/testutil"
	"github.com/pivotal/gp-stream-server/common/jobconfig"
	"github.com/pivotal/gp-stream-server/utils/testhelper"
)

// Check that an application name in pg_stat_activity exists matching to the expected name
func checkApplicationName(expectedAppName string) {
	result := make([]int, 0)
	err := testdb.Select(&result, "SELECT count(*) FROM pg_stat_activity WHERE application_name=$1", expectedAppName)
	Expect(err).To(BeNil())
	Expect(result).NotTo(Equal(0))
}

var _ = Describe("kafkloader end to end integration tests", func() {
	Describe("file load failed", func() {
		It("wrong database credential, start command fail", func() {
			var output testutil.CliOutput
			var err error
			ctx, canl := context.WithTimeout(totalCtx, time.Minute)
			defer canl()
			configFile := testutil.GetTestDataPath("end2end_file_load_wrong_db_credential.yml")
			flag := testutil.WithArgument(testutil.EmptyFlag(), configFile)
			flag = testutil.WithQeof(flag)
			// Due to the time issue, don't check the load result. Instead, check the wait output.
			_, _ = loader.Load(ctx, flag)
			output, err = loader.Wait(ctx) // to free resources
			Expect(err).NotTo(BeNil())
			// Error message will be different if kerberos enabled
			Expect(output).To(
				SatisfyAny(
					testutil.MatchPattern(`no pg_hba.conf entry .* user "wrong"`),
					testutil.MatchPattern(`pq: authentication failed for user.*`)))
		})

		It("file doesn't exist", func() {
			var output testutil.CliOutput
			var err error
			testhelper.AssertQueryRuns(testdb, "CREATE TABLE tbl_1_column_text(c1 TEXT);")
			ctx, canl := context.WithTimeout(totalCtx, time.Minute)
			defer canl()
			configFile := testutil.GetTestDataPath("simple_correct_file_without_file.yml")
			config, err := jobconfig.ParseConfig(configFile)
			Expect(err).To(BeNil())
			filepath := config.ForeignSourceFile.Source.GetFilePath()
			os.Remove(filepath)
			flag := testutil.WithArgument(testutil.EmptyFlag(), configFile)
			flag = testutil.WithQeof(flag)
			// Due to the time issue, don't check the load result. Instead, check the wait output.
			_, _ = loader.Load(ctx, flag)
			output, err = loader.Wait(ctx)
			Expect(err).ToNot(BeNil())
			Expect(output).To(testutil.MatchPattern("File not found"))
		})
	})
	Describe("file load end_to_end runs successfully", func() {
		var (
			ctx  context.Context
			canl context.CancelFunc
		)
		BeforeEach(func() {
			testhelper.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_1_column_text;")
			testhelper.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_1_column_int;")
			ctx, canl = context.WithTimeout(totalCtx, time.Minute)
		})

		It("load 1000 lines from file into database", func() {
			testhelper.AssertQueryRuns(testdb, "CREATE TABLE tbl_1_column_text(c1 TEXT);")
			defer canl()
			numLines := 1000
			messages := make([]string, numLines)
			for i := 0; i < numLines; i++ {
				messages[i] = fmt.Sprintf("message %d", i)
			}
			configFile := testutil.GetTestDataPath("simple_correct_file.yml")
			config, err := jobconfig.ParseConfig(configFile)
			Expect(err).To(BeNil())
			filepath := config.ForeignSourceFile.Source.GetFilePath()
			testutil.WriteDataToFile(filepath, messages)
			flag := testutil.WithArgument(testutil.EmptyFlag(), configFile)
			flag = testutil.WithQeof(flag)
			_, err = loader.Load(ctx, flag)
			Expect(err).To(BeNil())
			_, err = loader.Wait(ctx)
			Expect(err).To(BeNil())
			result := make([]int, 0)
			err = testdb.Select(&result, "SELECT count(*) from tbl_1_column_text;")
			Expect(err).To(BeNil())
			Expect(result[0]).To(Equal(numLines))
			checkApplicationName("simple_correct_file")
		})

		It("load 1000 lines GBK-encoded data from file into database", func() {
			testhelper.AssertQueryRuns(testdb, "CREATE TABLE tbl_1_column_text(c1 TEXT);")
			defer canl()
			numLines := 1000
			messages := make([]string, numLines)
			for i := 0; i < numLines; i++ {
				encoding_message, _ := testutil.Utf8ToGbk([]byte("一二三四五六七八九"))
				messages[i] = encoding_message
			}
			configFile := testutil.GetTestDataPath("simple_correct_file_GBK.yml")
			config, err := jobconfig.ParseConfig(configFile)
			Expect(err).To(BeNil())
			filepath := config.ForeignSourceFile.Source.GetFilePath()
			testutil.WriteDataToFile(filepath, messages)
			flag := testutil.WithArgument(testutil.EmptyFlag(), configFile)
			flag = testutil.WithQeof(flag)
			_, err = loader.Load(ctx, flag)
			Expect(err).To(BeNil())
			_, err = loader.Wait(ctx)
			Expect(err).To(BeNil())
			result := make([]int, 0)
			err = testdb.Select(&result, "SELECT count(*) from tbl_1_column_text;")
			Expect(err).To(BeNil())
			Expect(result[0]).To(Equal(numLines))
		})

		It("load data with output filter from file into database, v2", func() {
			testhelper.AssertQueryRuns(testdb, "CREATE TABLE tbl_1_column_int(c1 int);")
			defer canl()
			numLines := 1000
			messages := make([]string, numLines)
			for i := 0; i < numLines; i++ {
				messages[i] = fmt.Sprintf("%d", i)
			}
			configFile := testutil.GetTestDataPath("simple_correct_output_filter_v2.yml")
			config, err := jobconfig.ParseConfig(configFile)
			Expect(err).To(BeNil())
			filepath := config.ForeignSourceFile.Source.GetFilePath()
			testutil.WriteDataToFile(filepath, messages)
			flag := testutil.WithArgument(testutil.EmptyFlag(), configFile)
			flag = testutil.WithQeof(flag)
			_, err = loader.Load(ctx, flag)
			Expect(err).To(BeNil())
			_, err = loader.Wait(ctx)
			Expect(err).To(BeNil())
			result := make([]int, 0)
			err = testdb.Select(&result, "SELECT count(*) from tbl_1_column_int;")
			Expect(err).To(BeNil())
			Expect(result[0]).To(Equal(500))
		})

		It("load data with output filter from file into database, v3", func() {
			testhelper.AssertQueryRuns(testdb, "CREATE TABLE tbl_1_column_int(c1 int);")
			defer canl()
			numLines := 1000
			messages := make([]string, numLines)
			for i := 0; i < numLines; i++ {
				messages[i] = fmt.Sprintf("%d", i)
			}
			configFile := testutil.GetTestDataPath("simple_correct_output_filter_v3.yml")
			config, err := parse.OmniParseFileToJobConfig(configFile, nil)
			Expect(err).To(BeNil())
			filepath := config.ForeignSourceFile.Source.GetFilePath()
			testutil.WriteDataToFile(filepath, messages)
			flag := testutil.WithArgument(testutil.EmptyFlag(), configFile)
			flag = testutil.WithQeof(flag)
			_, err = loader.Load(ctx, flag)
			Expect(err).To(BeNil())
			_, err = loader.Wait(ctx)
			Expect(err).To(BeNil())
			result := make([]int, 0)
			err = testdb.Select(&result, "SELECT count(*) from tbl_1_column_int;")
			Expect(err).To(BeNil())
			Expect(result[0]).To(Equal(500))
		})

		It("load 1000 lines from file into database by v3 job config without error limit", func() {
			testhelper.AssertQueryRuns(testdb, "CREATE TABLE tbl_1_column_text(c1 TEXT);")
			defer canl()
			numLines := 1000
			messages := make([]string, numLines)
			for i := 0; i < numLines; i++ {
				messages[i] = fmt.Sprintf("message %d", i)
			}

			configFile := testutil.GetTestDataPath("v3_simple_correct_file_without_error_limit.yml")
			config, err := parse.OmniParseFileToJobConfig(configFile, nil)
			Expect(err).To(BeNil())

			filepath := config.ForeignSourceFile.Source.GetFilePath()
			testutil.WriteDataToFile(filepath, messages)
			flag := testutil.WithArgument(testutil.EmptyFlag(), configFile)
			flag = testutil.WithQeof(flag)
			_, err = loader.Load(ctx, flag)
			Expect(err).To(BeNil())
			_, err = loader.Wait(ctx)
			Expect(err).To(BeNil())
			result := make([]int, 0)
			err = testdb.Select(&result, "SELECT count(*) from tbl_1_column_text;")
			Expect(err).To(BeNil())
			Expect(result[0]).To(Equal(numLines))
		})

		It("load data by v3 job config without error limit and expect failed", func() {
			testhelper.AssertQueryRuns(testdb, "CREATE TABLE tbl_1_column_text(c1 int);")
			defer canl()
			messages := make([]string, 2)
			// correct format message
			messages[0] = "1"
			// wrong format message
			messages[1] = "message 2"

			configFile := testutil.GetTestDataPath("v3_simple_correct_file_int_without_error_limit.yml")
			config, err := parse.OmniParseFileToJobConfig(configFile, nil)
			Expect(err).To(BeNil())

			filepath := config.ForeignSourceFile.Source.GetFilePath()
			testutil.WriteDataToFile(filepath, messages)
			flag := testutil.WithArgument(testutil.EmptyFlag(), configFile)
			flag = testutil.WithQeof(flag)
			_, err = loader.Load(ctx, flag)
			Expect(err).To(BeNil())

			_, err = loader.Wait(ctx)
			Expect(err).NotTo(BeNil())
		})

		It("load 1000 lines 3 times from file into database", func() {
			testhelper.AssertQueryRuns(testdb, "CREATE TABLE tbl_1_column_text(c1 TEXT);")
			defer canl()
			numLines := 1000
			messages := make([]string, numLines)
			for i := 0; i < numLines; i++ {
				messages[i] = fmt.Sprintf("message %d", i)
			}
			configFile := testutil.GetTestDataPath("simple_correct_file.yml")
			config, err := jobconfig.ParseConfig(configFile)
			Expect(err).To(BeNil())
			filepath := config.ForeignSourceFile.Source.GetFilePath()
			testutil.WriteDataToFile(filepath, messages)

			// load job
			flag := testutil.WithArgument(testutil.EmptyFlag(), configFile)
			flag = testutil.WithQeof(flag)
			_, err = loader.Load(ctx, flag)
			Expect(err).To(BeNil())
			_, err = loader.Wait(ctx)
			Expect(err).To(BeNil())
			_, err = loader.Load(ctx, flag)
			Expect(err).To(BeNil())
			_, err = loader.Wait(ctx)
			Expect(err).To(BeNil())
			_, err = loader.Load(ctx, flag)
			Expect(err).To(BeNil())
			_, err = loader.Wait(ctx)
			Expect(err).To(BeNil())

			// check results
			result := make([]int, 0)
			err = testdb.Select(&result, "SELECT count(*) from tbl_1_column_text;")
			Expect(err).To(BeNil())
			Expect(result[0]).To(Equal(numLines * 3))
		})

		It("load a folder of files", func() {
			testhelper.AssertQueryRuns(testdb, "CREATE TABLE tbl_1_column_text(c1 TEXT);")
			defer canl()
			dir := "/tmp/fileload_data"
			err := exec.Command("rm", "-rf", dir).Run()
			Expect(err).To(BeNil())
			_ = exec.Command("mkdir", dir).Run()
			numLines := 1000
			messages := make([]string, numLines)
			for i := 0; i < numLines; i++ {
				messages[i] = fmt.Sprintf("message %d", i)
			}
			numFiles := 10
			for i := 0; i < numFiles; i++ {
				p := fmt.Sprintf("%s/%d.csv", dir, i)
				testutil.WriteDataToFile(p, messages)
			}

			configFile := testutil.GetTestDataPath("end2end_file_folder.yml")
			flag := testutil.WithArgument(testutil.EmptyFlag(), configFile)
			flag = testutil.WithQeof(flag)
			_, err = loader.Load(ctx, flag)
			Expect(err).To(BeNil())
			_, err = loader.Wait(ctx)
			Expect(err).To(BeNil())
			result := make([]int, 0)
			err = testdb.Select(&result, "SELECT count(*) from tbl_1_column_text;")
			Expect(err).To(BeNil())
			Expect(result[0]).To(Equal(numLines * numFiles))
		})

		It("load a folder of files with Unicode", func() {
			testhelper.AssertQueryRuns(testdb, "CREATE TABLE tbl_1_column_text(c1 TEXT);")
			defer canl()
			dir := "/tmp/fileload_data"
			err := exec.Command("rm", "-rf", dir).Run()
			Expect(err).To(BeNil())
			_ = exec.Command("mkdir", dir).Run()
			numLines := 1000
			messages := make([]string, numLines)
			for i := 0; i < numLines; i++ {
				messages[i] = "一二三四五六七八九十"
			}
			numFiles := 10
			for i := 0; i < numFiles; i++ {
				p := fmt.Sprintf("%s/%d.csv", dir, i)
				testutil.WriteDataToFile(p, messages)
			}

			configFile := testutil.GetTestDataPath("end2end_file_csv_with_encoding.yml")
			flag := testutil.WithArgument(testutil.EmptyFlag(), configFile)
			flag = testutil.WithQeof(flag)
			_, err = loader.Load(ctx, flag)
			Expect(err).To(BeNil())
			_, err = loader.Wait(ctx)
			Expect(err).To(BeNil())
			result := make([]int, 0)
			err = testdb.Select(&result, "SELECT count(*) from tbl_1_column_text;")
			Expect(err).To(BeNil())
			Expect(result[0]).To(Equal(numLines * numFiles))
		})

		It("load a folder of files with mismatch encoding", func() {
			testhelper.AssertQueryRuns(testdb, "CREATE TABLE tbl_1_column_text(c1 TEXT);")
			defer canl()
			dir := "/tmp/fileload_data"
			err := exec.Command("rm", "-rf", dir).Run()
			Expect(err).To(BeNil())
			_ = exec.Command("mkdir", dir).Run()
			numLines := 1000
			messages := make([]string, numLines)
			for i := 0; i < numLines; i++ {
				messages[i] = "一二三四五六七八九十"
			}
			numFiles := 10
			for i := 0; i < numFiles; i++ {
				p := fmt.Sprintf("%s/%d.csv", dir, i)
				testutil.WriteDataToFile(p, messages)
			}

			configFile := testutil.GetTestDataPath("end2end_file_csv_with_mismatch_encoding.yml")
			flag := testutil.WithArgument(testutil.EmptyFlag(), configFile)
			flag = testutil.WithQeof(flag)
			_, err = loader.Load(ctx, flag)
			Expect(err).To(BeNil())
			_, err = loader.Wait(ctx)
			Expect(err).NotTo(BeNil())
		})

		It("load a folder of files with newline in the end of data file", func() {
			testhelper.AssertQueryRuns(testdb, "CREATE TABLE tbl_1_column_text(c1 TEXT);")
			defer canl()
			dir := "/tmp/fileload_data"
			err := exec.Command("rm", "-rf", dir).Run()
			Expect(err).To(BeNil())
			_ = exec.Command("mkdir", dir).Run()
			numLines := 1000
			messages := make([]string, numLines)
			for i := 0; i < numLines; i++ {
				messages[i] = fmt.Sprintf("message %d", i)
			}
			numFiles := 10
			for i := 0; i < numFiles; i++ {
				p := fmt.Sprintf("%s/%d.csv", dir, i)
				testutil.WriteDataToFileWithNewLine(p, messages)
			}

			configFile := testutil.GetTestDataPath("end2end_file_folder.yml")
			flag := testutil.WithArgument(testutil.EmptyFlag(), configFile)
			flag = testutil.WithQeof(flag)
			_, err = loader.Load(ctx, flag)
			Expect(err).To(BeNil())
			_, err = loader.Wait(ctx)
			Expect(err).To(BeNil())
			result := make([]int, 0)
			err = testdb.Select(&result, "SELECT count(*) from tbl_1_column_text;")
			Expect(err).To(BeNil())
			Expect(result[0]).To(Equal(numLines * numFiles))
		})

		It("load multiple folders", func() {
			testhelper.AssertQueryRuns(testdb, "CREATE TABLE tbl_1_column_text(c1 TEXT);")
			defer canl()
			_, err := exec.Command("rm", "-rf", "/tmp/fileload_data_multi_*").CombinedOutput()
			Expect(err).To(BeNil())

			dir := "/tmp/fileload_data_multi_"
			numLines := 1000
			messages := make([]string, numLines)
			for i := 0; i < numLines; i++ {
				messages[i] = fmt.Sprintf("message %d", i)
			}

			numFolders := 5
			numFiles := 10
			for i := 0; i < numFolders; i++ {
				d := fmt.Sprintf("%s%d", dir, i)
				_ = exec.Command("mkdir", d).Run()
				for j := 0; j < numFiles; j++ {
					p := fmt.Sprintf("%s/%d.csv", d, j)
					testutil.WriteDataToFile(p, messages)
				}
			}

			configFile := testutil.GetTestDataPath("end2end_file_multi_folder.yml")
			flag := testutil.WithArgument(testutil.EmptyFlag(), configFile)
			flag = testutil.WithQeof(flag)
			_, err = loader.Load(ctx, flag)
			Expect(err).To(BeNil())
			_, err = loader.Wait(ctx)
			Expect(err).To(BeNil())
			result := make([]int, 0)
			err = testdb.Select(&result, "SELECT count(*) from tbl_1_column_text;")
			Expect(err).To(BeNil())
			Expect(result[0]).To(Equal(numLines * numFiles * numFolders))
		})

		It("load a folder of files, hit error limit in between", func() {
			testhelper.AssertQueryRuns(testdb, "CREATE TABLE tbl_1_column_int(c1 int);")
			defer canl()
			dir := "/tmp/fileload_data"
			err := exec.Command("rm", "-rf", dir).Run()
			Expect(err).To(BeNil())
			_ = exec.Command("mkdir", dir).Run()
			numLines := 1000
			messages := make([]string, numLines)
			for i := 0; i < numLines; i++ {
				messages[i] = fmt.Sprintf("%d", i)
			}
			numFiles := 10
			for i := 0; i < numFiles; i++ {
				p := fmt.Sprintf("%s/%d.csv", dir, i)
				testutil.WriteDataToFile(p, messages)
			}

			// Files with wrong data
			for i := 0; i < numLines; i++ {
				messages[i] = "abcdefghijklmnopqrstuvwxyz"
			}
			p := fmt.Sprintf("%s/%d.csv", dir, numFiles/2)
			testutil.WriteDataToFile(p, messages)

			configFile := testutil.GetTestDataPath("end2end_file_folder_error_limit.yml")
			flag := testutil.WithArgument(testutil.EmptyFlag(), configFile)
			flag = testutil.WithQeof(flag)
			_, _ = loader.Load(ctx, flag)
			outputs, err := loader.Wait(ctx)
			Expect(err).NotTo(BeNil(), outputs)

			result := make([]int, 0)
			err = testdb.Select(&result, "SELECT count(*) from tbl_1_column_int;")
			Expect(err).To(BeNil())
			Expect(result[0]).To(Equal(0))
		})

		It("load with shadow password", func() {
			err := exec.Command(testutil.GetTestDataPath("add_user.bash"), "testdb").Run()
			Expect(err).To(BeNil())
			testhelper.AssertQueryRuns(testdb, "CREATE TABLE tbl_1_column_text(c1 TEXT);")
			defer canl()
			numLines := 1000
			messages := make([]string, numLines)
			for i := 0; i < numLines; i++ {
				messages[i] = fmt.Sprintf("message %d", i)
			}
			configFile := testutil.GetTestDataPath("use_shadow_password.yml")
			config, err := jobconfig.ParseConfig(configFile)
			Expect(err).To(BeNil())
			filepath := config.ForeignSourceFile.Source.GetFilePath()
			testutil.WriteDataToFile(filepath, messages)
			flag := testutil.WithArgument(testutil.EmptyFlag(), configFile)
			flag = testutil.WithQeof(flag)
			_, err = loader.Load(ctx, flag)
			Expect(err).To(BeNil())
			_, err = loader.Wait(ctx)
			Expect(err).To(BeNil())
			result := make([]int, 0)
			err = testdb.Select(&result, "SELECT count(*) from tbl_1_column_text;")
			Expect(err).To(BeNil())
			Expect(result[0]).To(Equal(numLines))
		})

		It("load from pipe, job status is running", func() {
			testhelper.AssertQueryRuns(testdb, "CREATE TABLE tbl_1_column_text(c1 TEXT);")
			defer canl()

			configFile := testutil.GetTestDataPath("simple_correct_file.yml")
			config, err := jobconfig.ParseConfig(configFile)
			Expect(err).To(BeNil())
			filepath := config.ForeignSourceFile.Source.GetFilePath()

			_ = os.Remove(filepath)
			_ = syscall.Mkfifo(filepath, 0644)

			jobid := "job status check"
			flags := testutil.WithArgument(testutil.EmptyFlag(), configFile)
			flags = testutil.WithJobName(flags, jobid)
			_, err = testutil.RunCliSubmit(ctx, flags)
			Expect(err).To(BeNil())
			flags = testutil.WithArgument(testutil.EmptyFlag(), jobid)
			_, err = testutil.RunCliStart(ctx, flags)
			Expect(err).To(BeNil())

			got, err := testutil.RunCliList(ctx, testutil.EmptyFlag())
			Expect(err).To(BeNil())
			Expect(string(got)).To(MatchRegexp(jobid + ".*JOB_RUNNING"))
			f, err := os.OpenFile(filepath, os.O_WRONLY, os.ModeNamedPipe)
			Expect(err).To(BeNil())
			_, err = f.Write([]byte("abc"))
			Expect(err).To(BeNil())
			f.Close()
			flags = testutil.WithArgument(testutil.EmptyFlag(), jobid)
			o, err := testutil.RunCliWait(ctx, flags)
			Expect(err).To(BeNil(), string(o))
		})

		It("load from file with csv full option", func() {
			testhelper.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_3_column;")
			testhelper.AssertQueryRuns(testdb, "CREATE TABLE tbl_3_column(c1 int, c2 text, c3 text);")
			defer canl()

			configFile := testutil.GetTestDataPath("end2end_file_csv_with_full_option.yml")
			config, err := jobconfig.ParseConfig(configFile)
			Expect(err).To(BeNil())

			rows := []string{
				"id;value;note",
				"0;value1;note1",
				"1;'aaa,|'bbb';NA",
				"2;value2",
			}

			filepath := config.ForeignSourceFile.Source.GetFilePath()
			testutil.WriteDataToFile(filepath, rows)

			flag := testutil.WithArgument(testutil.EmptyFlag(), configFile)
			flag = testutil.WithQeof(flag)
			_, err = loader.Load(ctx, flag)
			Expect(err).To(BeNil())

			_, err = loader.Wait(ctx)
			Expect(err).To(BeNil())

			data := make([]struct {
				C1 interface{}
				C2 interface{}
				C3 interface{}
			}, 0)

			err = testdb.Select(&data, "SELECT * from tbl_3_column order by c1;")

			Expect(err).To(BeNil())
			Expect(len(data)).To(Equal(3))
			Expect(fmt.Sprintf("%v", data[0])).To(Equal("{0 value1 note1}"))
			Expect(fmt.Sprintf("%v", data[1])).To(Equal(`{1 aaa,'bbb <nil>}`))
			Expect(fmt.Sprintf("%v", data[2])).To(Equal(`{2 value2 <nil>}`))
		})

		It("load from file with config that has escape character option", func() {
			testhelper.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_3_column;")
			testhelper.AssertQueryRuns(testdb, "CREATE TABLE tbl_3_column(c1 int, c2 text, c3 text);")
			defer canl()

			configFile := testutil.GetTestDataPath("end2end_file_csv_with_escape_character.yml")
			config, err := jobconfig.ParseConfig(configFile)
			Expect(err).To(BeNil())

			rows := []string{
				"id\x12value\x12note",
				"0\x12value1\x12note1",
				"1\x12\x13aaa,\x14\x13bbb\x13\x12NA",
				"2\x12value2",
				"3\x12value2\x12\x13data\x14\x13data\x13",
			}

			filepath := config.ForeignSourceFile.Source.GetFilePath()
			testutil.WriteDataToFile(filepath, rows)

			flag := testutil.WithArgument(testutil.EmptyFlag(), configFile)
			flag = testutil.WithQeof(flag)
			_, err = loader.Load(ctx, flag)
			Expect(err).To(BeNil())

			_, err = loader.Wait(ctx)
			Expect(err).To(BeNil())

			data := make([]struct {
				C1 interface{}
				C2 interface{}
				C3 interface{}
			}, 0)

			err = testdb.Select(&data, "SELECT * from tbl_3_column order by c1;")

			Expect(err).To(BeNil())
			Expect(len(data)).To(Equal(4))
			Expect(fmt.Sprintf("%v", data[0])).To(Equal("{0 value1 note1}"))
			Expect(fmt.Sprintf("%v", data[1])).To(Equal("{1 aaa,\x13bbb <nil>}"))
			Expect(fmt.Sprintf("%v", data[2])).To(Equal("{2 value2 <nil>}"))
			Expect(fmt.Sprintf("%v", data[3])).To(Equal("{3 value2 data\x13data}"))
		})

		It("load from exec python", func() {
			testhelper.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_3_column;")
			testhelper.AssertQueryRuns(testdb, "CREATE TABLE tbl_3_column(c1 int, c2 text, c3 text);")
			defer canl()

			configFile := testutil.GetTestDataPath("end2end_file_exec_python.yml")

			flag := testutil.WithArgument(testutil.EmptyFlag(), configFile)
			flag = testutil.WithQeof(flag)
			_, err := loader.Load(ctx, flag)
			Expect(err).To(BeNil())

			_, err = loader.Wait(ctx)
			Expect(err).To(BeNil())

			data := make([]struct {
				C1 interface{}
				C2 interface{}
				C3 interface{}
			}, 0)

			err = testdb.Select(&data, "SELECT * from tbl_3_column order by c1;")

			Expect(err).To(BeNil())
			Expect(len(data)).To(Equal(3))
			Expect(fmt.Sprintf("%v", data[0])).To(Equal("{0 'aa bb}"))
			Expect(fmt.Sprintf("%v", data[1])).To(Equal("{1 'aa bb}"))
			Expect(fmt.Sprintf("%v", data[2])).To(Equal("{2 'aa bb}"))
		})

		It("load from exec python fail", func() {
			testhelper.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_3_column;")
			testhelper.AssertQueryRuns(testdb, "CREATE TABLE tbl_3_column(c1 int, c2 text, c3 text);")
			defer canl()

			configFile := testutil.GetTestDataPath("end2end_file_exec_python_fail.yml")

			flag := testutil.WithArgument(testutil.EmptyFlag(), configFile)
			flag = testutil.WithQeof(flag)
			_, err := loader.Load(ctx, flag)
			Expect(err).To(BeNil())

			output, _ := loader.Wait(ctx)
			Expect(output).To(testutil.MatchPattern("division .*by zero"))

			data := make([]struct {
				C1 interface{}
				C2 interface{}
				C3 interface{}
			}, 0)

			err = testdb.Select(&data, "SELECT * from tbl_3_column order by c1;")
			Expect(err).To(BeNil())
			Expect(len(data)).To(Equal(0))
		})

		It("load from exec not fail but stderr", func() {
			testhelper.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_3_column;")
			testhelper.AssertQueryRuns(testdb, "CREATE TABLE tbl_3_column(c1 int, c2 text, c3 text);")
			defer canl()

			configFile := testutil.GetTestDataPath("end2end_file_exec_python_stderr.yml")

			flag := testutil.WithArgument(testutil.EmptyFlag(), configFile)
			flag = testutil.WithQeof(flag)
			_, err := loader.Load(ctx, flag)
			Expect(err).To(BeNil())

			output, _ := loader.Wait(ctx)
			fmt.Println("output:", output)
			//Expect(output).To(testutil.MatchPattern("integer division or modulo by zero"))

			data := make([]struct {
				C1 interface{}
				C2 interface{}
				C3 interface{}
			}, 0)

			err = testdb.Select(&data, "SELECT * from tbl_3_column order by c1;")
			Expect(err).To(BeNil())
			Expect(len(data)).To(Equal(3))
			Expect(fmt.Sprintf("%v", data[0])).To(Equal("{0 'aa bb}"))
			Expect(fmt.Sprintf("%v", data[1])).To(Equal("{1 'aa bb}"))
			Expect(fmt.Sprintf("%v", data[2])).To(Equal("{2 'aa bb}"))
		})

		It("load multi-line delimited formatter data with quote", func() {
			ctx, canl := context.WithTimeout(totalCtx, 1*time.Minute)
			defer canl()
			testhelper.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_2_columns;")
			testhelper.AssertQueryRuns(testdb, "CREATE TABLE tbl_2_columns(c1 text, c2 text);")

			configFile := testutil.GetTestDataPath("end2end_file_multi_line_with_quote_delimited.yml")
			config, err := jobconfig.ParseConfig(configFile)
			Expect(err).To(BeNil())

			rows := []string{ //WriteDataToFileWithNewLine will add '\n' after every line
				"&111&;&111&*",
				"&222|||||&;&;&222|||||&*\n&*",
				"&333||||&;&333||||&*",
			}

			filepath := config.ForeignSourceFile.Source.GetFilePath()
			testutil.WriteDataToFileWithNewLine(filepath, rows)

			flag := testutil.WithArgument(testutil.EmptyFlag(), configFile)
			flag = testutil.WithQeof(flag)
			_, err = loader.Load(ctx, flag)
			Expect(err).To(BeNil())
			_, err = loader.Wait(ctx)
			Expect(err).To(BeNil())

			data := make([]struct {
				C1 interface{}
				C2 interface{}
			}, 0)

			err = testdb.Select(&data, "SELECT * from tbl_2_columns order by c1;")

			Expect(err).To(BeNil())
			Expect(len(data)).To(Equal(3))
			Expect(fmt.Sprintf("%v", data[0])).To(Equal("{111 111}"))
			Expect(fmt.Sprintf("%v", data[1])).To(Equal("{222||&; 222||&*\n}"))
			Expect(fmt.Sprintf("%v", data[2])).To(Equal("{333|| 333||}"))
		})

		It("load multi-line delimited formatter GBK-encoded data with quote", func() {
			ctx, canl := context.WithTimeout(totalCtx, 1*time.Minute)
			defer canl()
			testhelper.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_2_columns;")
			testhelper.AssertQueryRuns(testdb, "CREATE TABLE tbl_2_columns(c1 text, c2 text);")

			configFile := testutil.GetTestDataPath("end2end_file_multi_line_with_quote_delimited_GBK.yml")
			config, err := jobconfig.ParseConfig(configFile)
			Expect(err).To(BeNil())

			rows := []string{ //WriteDataToFileWithNewLine will add '\n' after every line
				"&一一一&;&一一一&*",
				"&二二二|||||&;&;&二二二|||||&*\n&*",
				"&三三三||||&;&三三三||||&*",
			}

			filepath := config.ForeignSourceFile.Source.GetFilePath()
			testutil.WriteDataToFileWithNewLineWithGBK(filepath, rows)

			flag := testutil.WithArgument(testutil.EmptyFlag(), configFile)
			flag = testutil.WithQeof(flag)
			_, err = loader.Load(ctx, flag)
			Expect(err).To(BeNil())
			_, err = loader.Wait(ctx)
			Expect(err).To(BeNil())

			data := make([]struct {
				C1 interface{}
				C2 interface{}
			}, 0)

			err = testdb.Select(&data, "SELECT * from tbl_2_columns order by c1;")

			Expect(err).To(BeNil())
			Expect(len(data)).To(Equal(3))
			Expect(fmt.Sprintf("%v", data[0])).To(Equal("{一一一 一一一}"))
			Expect(fmt.Sprintf("%v", data[2])).To(Equal("{二二二||&; 二二二||&*\n}"))
			Expect(fmt.Sprintf("%v", data[1])).To(Equal("{三三三|| 三三三||}"))
		})

		It("load multi-line delimited formatter data without quote", func() {
			ctx, canl := context.WithTimeout(totalCtx, 1*time.Minute)
			defer canl()
			testhelper.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_2_columns;")
			testhelper.AssertQueryRuns(testdb, "CREATE TABLE tbl_2_columns(c1 text, c2 text);")

			configFile := testutil.GetTestDataPath("end2end_file_multi_line_without_quote_delimited.yml")
			config, err := jobconfig.ParseConfig(configFile)
			Expect(err).To(BeNil())

			rows := []string{ //WriteDataToFileWithNewLine will add '\n' after every line
				"111;111*",
				"222|||||;;222|||||*\n*",
				"333||||;333||||*",
			}

			filepath := config.ForeignSourceFile.Source.GetFilePath()
			testutil.WriteDataToFileWithNewLine(filepath, rows)

			flag := testutil.WithArgument(testutil.EmptyFlag(), configFile)
			flag = testutil.WithQeof(flag)
			_, err = loader.Load(ctx, flag)
			Expect(err).To(BeNil())
			_, err = loader.Wait(ctx)
			Expect(err).To(BeNil())

			data := make([]struct {
				C1 interface{}
				C2 interface{}
			}, 0)

			err = testdb.Select(&data, "SELECT * from tbl_2_columns order by c1;")

			Expect(err).To(BeNil())
			Expect(len(data)).To(Equal(3))
			Expect(fmt.Sprintf("%v", data[0])).To(Equal("{111 111}"))
			Expect(fmt.Sprintf("%v", data[1])).To(Equal("{222||; 222||*\n}"))
			Expect(fmt.Sprintf("%v", data[2])).To(Equal("{333|| 333||}"))
		})

		It("load multi-line delimited formatter GBK-encoded data without quote", func() {
			ctx, canl := context.WithTimeout(totalCtx, 1*time.Minute)
			defer canl()
			testhelper.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_2_columns;")
			testhelper.AssertQueryRuns(testdb, "CREATE TABLE tbl_2_columns(c1 text, c2 text);")

			configFile := testutil.GetTestDataPath("end2end_file_multi_line_without_quote_delimited_GBK.yml")
			config, err := jobconfig.ParseConfig(configFile)
			Expect(err).To(BeNil())

			rows := []string{ //WriteDataToFileWithNewLine will add '\n' after every line
				"一一一;一一一*",
				"二二二|||||;;二二二|||||*\n*",
				"三三三||||;三三三||||*",
			}

			filepath := config.ForeignSourceFile.Source.GetFilePath()
			testutil.WriteDataToFileWithNewLineWithGBK(filepath, rows)

			flag := testutil.WithArgument(testutil.EmptyFlag(), configFile)
			flag = testutil.WithQeof(flag)
			_, err = loader.Load(ctx, flag)
			Expect(err).To(BeNil())
			_, err = loader.Wait(ctx)
			Expect(err).To(BeNil())

			data := make([]struct {
				C1 interface{}
				C2 interface{}
			}, 0)

			err = testdb.Select(&data, "SELECT * from tbl_2_columns order by c1;")

			Expect(err).To(BeNil())
			Expect(len(data)).To(Equal(3))
			Expect(fmt.Sprintf("%v", data[0])).To(Equal("{一一一 一一一}"))
			Expect(fmt.Sprintf("%v", data[1])).To(Equal("{三三三|| 三三三||}"))
			Expect(fmt.Sprintf("%v", data[2])).To(Equal("{二二二||; 二二二||*\n}"))
		})

		It("load a fixedwidth file", func() {
			testhelper.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_ext_fixedwidth;")
			testhelper.AssertQueryRuns(testdb, `CREATE TABLE tbl_ext_fixedwidth(s1 char(4),s2 char(3),s3 char(2));`)
			defer canl()

			numLines := 10
			messages := make([]string, numLines)
			for i := 0; i < numLines; i++ {
				messages[i] = "abcdefghi"
			}

			configFile := testutil.GetTestDataPath("end2end_fixed_width_file.yml")
			config, err := jobconfig.ParseConfig(configFile)
			Expect(err).To(BeNil())
			filepath := config.ForeignSourceFile.Source.GetFilePath()
			err = exec.Command("rm", "-f", filepath).Run()
			Expect(err).To(BeNil())

			testutil.WriteDataToFileWithNewLine(filepath, messages)
			flag := testutil.WithArgument(testutil.EmptyFlag(), configFile)
			flag = testutil.WithQeof(flag)
			_, err = loader.Load(ctx, flag)
			Expect(err).To(BeNil())
			_, err = loader.Wait(ctx)
			Expect(err).To(BeNil())

			result := make([]int, 0)
			err = testdb.Select(&result, "SELECT count(*) from tbl_ext_fixedwidth;")
			Expect(err).To(BeNil())
			Expect(result[0]).To(Equal(numLines))
		})

		It("load a folder of custom files", func() {
			testhelper.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_ext_fixedwidth;")
			testhelper.AssertQueryRuns(testdb, `CREATE TABLE tbl_ext_fixedwidth(s1 char(4),s2 char(3),s3 char(2));`)
			defer canl()

			dir := "/tmp/fileload_fixedwidth_folder"
			err := exec.Command("rm", "-rf", dir).Run()
			Expect(err).To(BeNil())
			err = exec.Command("mkdir", dir).Run()
			Expect(err).To(BeNil())

			numLines := 10
			messages := make([]string, numLines)
			for i := 0; i < numLines; i++ {
				messages[i] = "abcdefghi"
			}

			numFiles := 10
			for i := 0; i < numFiles; i++ {
				p := fmt.Sprintf("%s/%d", dir, i)
				testutil.WriteDataToFileWithNewLine(p, messages)
			}

			configFile := testutil.GetTestDataPath("end2end_fixed_width_folder.yml")
			_, err = jobconfig.ParseConfig(configFile)
			Expect(err).To(BeNil())
			flag := testutil.WithArgument(testutil.EmptyFlag(), configFile)
			flag = testutil.WithQeof(flag)
			_, err = loader.Load(ctx, flag)
			Expect(err).To(BeNil())
			_, err = loader.Wait(ctx)
			Expect(err).To(BeNil())

			result := make([]int, 0)
			err = testdb.Select(&result, "SELECT count(*) from tbl_ext_fixedwidth;")
			Expect(err).To(BeNil())
			Expect(result[0]).To(Equal(numLines * numFiles))
		})

		It("load a fixedwidth file with multi types", func() {
			testhelper.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_ext_fixedwidth;")
			testhelper.AssertQueryRuns(testdb, `CREATE TABLE tbl_ext_fixedwidth(s1 char(2),s2 float,s3 int);`)
			defer canl()

			numLines := 10
			messages := make([]string, numLines)
			for i := 0; i < numLines; i++ {
				messages[i] = "ab3.1475"
			}

			configFile := testutil.GetTestDataPath("end2end_fixed_width_multi_type.yml")
			config, err := jobconfig.ParseConfig(configFile)
			Expect(err).To(BeNil())
			filepath := config.ForeignSourceFile.Source.GetFilePath()
			err = exec.Command("rm", "-f", filepath).Run()
			Expect(err).To(BeNil())

			testutil.WriteDataToFileWithNewLine(filepath, messages)
			flag := testutil.WithArgument(testutil.EmptyFlag(), configFile)
			flag = testutil.WithQeof(flag)
			_, err = loader.Load(ctx, flag)
			Expect(err).To(BeNil())
			_, err = loader.Wait(ctx)
			Expect(err).To(BeNil())

			result := make([]int, 0)
			err = testdb.Select(&result, "SELECT count(*) from tbl_ext_fixedwidth;")
			Expect(err).To(BeNil())
			Expect(result[0]).To(Equal(numLines))
		})

		It("load a fixedwidth file with incomplete ending", func() {
			testhelper.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_ext_fixedwidth;")
			testhelper.AssertQueryRuns(testdb, `CREATE TABLE tbl_ext_fixedwidth(s1 char(4),s2 char(3),s3 char(2));`)
			defer canl()

			numLines := 1000
			messages := make([]string, numLines)
			for i := 0; i < numLines-1; i++ {
				messages[i] = "abcdefghi"
			}
			messages[999] = "abcdefghi123"

			configFile := testutil.GetTestDataPath("end2end_fixed_width_file.yml")
			config, err := jobconfig.ParseConfig(configFile)
			Expect(err).To(BeNil())
			filepath := config.ForeignSourceFile.Source.GetFilePath()
			err = exec.Command("rm", "-f", filepath).Run()
			Expect(err).To(BeNil())

			testutil.WriteDataToFileWithNewLine(filepath, messages)
			flag := testutil.WithArgument(testutil.EmptyFlag(), configFile)
			flag = testutil.WithQeof(flag)

			_, _ = loader.Load(ctx, flag)
			outputs, err := loader.Wait(ctx)
			Expect(err).NotTo(BeNil(), outputs)

			result := make([]int, 0)
			err = testdb.Select(&result, "SELECT count(*) from tbl_ext_fixedwidth;")
			Expect(err).To(BeNil())
			Expect(result[0]).To(Equal(0))
		})

		It("load a fixedwidth file with incomplete at middle of file", func() {
			testhelper.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_ext_fixedwidth;")
			testhelper.AssertQueryRuns(testdb, `CREATE TABLE tbl_ext_fixedwidth(s1 char(4),s2 char(3),s3 char(2));`)
			defer canl()

			numLines := 1000
			messages := make([]string, numLines)
			for i := 0; i < 499; i++ {
				messages[i] = "abcdefghi"
			}
			messages[499] = "abcde"
			for i := 500; i < numLines; i++ {
				messages[i] = "abcdefghi"
			}

			configFile := testutil.GetTestDataPath("end2end_fixed_width_file.yml")
			config, err := jobconfig.ParseConfig(configFile)
			Expect(err).To(BeNil())
			filepath := config.ForeignSourceFile.Source.GetFilePath()
			err = exec.Command("rm", "-f", filepath).Run()
			Expect(err).To(BeNil())

			testutil.WriteDataToFileWithNewLine(filepath, messages)
			flag := testutil.WithArgument(testutil.EmptyFlag(), configFile)
			flag = testutil.WithQeof(flag)

			_, _ = loader.Load(ctx, flag)
			outputs, err := loader.Wait(ctx)
			Expect(err).NotTo(BeNil(), outputs)

			result := make([]int, 0)
			err = testdb.Select(&result, "SELECT count(*) from tbl_ext_fixedwidth;")
			Expect(err).To(BeNil())
			Expect(result[0]).To(Equal(0))
		})

		It("load a fixedwidth file partial success", func() {
			testhelper.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_ext_fixedwidth;")
			testhelper.AssertQueryRuns(testdb, `CREATE TABLE tbl_ext_fixedwidth(s1 char(4),s2 char(3),s3 char(2));`)
			defer canl()

			numLines := 1000
			messages := make([]string, numLines)
			for i := 0; i < numLines-10; i++ {
				messages[i] = "abcdefghi"
			}
			for i := numLines - 10; i < numLines; i++ {
				messages[i] = "abcdef"
			}

			configFile := testutil.GetTestDataPath("end2end_fixed_width_file_partial_success.yml")
			config, err := jobconfig.ParseConfig(configFile)
			Expect(err).To(BeNil())
			filepath := config.ForeignSourceFile.Source.GetFilePath()
			err = exec.Command("rm", "-f", filepath).Run()
			Expect(err).To(BeNil())

			testutil.WriteDataToFileWithNewLine(filepath, messages)
			flag := testutil.WithArgument(testutil.EmptyFlag(), configFile)
			flag = testutil.WithQeof(flag)

			_, err = loader.Load(ctx, flag)
			Expect(err).To(BeNil())
			_, err = loader.Wait(ctx)
			Expect(err).To(BeNil())

			result := make([]int, 0)
			err = testdb.Select(&result, "SELECT count(*) from tbl_ext_fixedwidth;")
			Expect(err).To(BeNil())
			Expect(result[0]).To(Equal(numLines - 10))
		})

		It("load a fixedwidth file failed with tasks", func() {
			testhelper.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_ext_fixedwidth;")
			testhelper.AssertQueryRuns(testdb, `CREATE TABLE tbl_ext_fixedwidth(s1 char(4),s2 char(3),s3 char(2));`)
			defer canl()

			numLines := 1000
			messages := make([]string, numLines)
			for i := 0; i < numLines-10; i++ {
				messages[i] = "abcdefghi"
			}
			for i := numLines - 10; i < numLines; i++ {
				messages[i] = "abcdef"
			}

			configFile := testutil.GetTestDataPath("end2end_fixed_width_failed_with_tasks.yml")
			config, err := jobconfig.ParseConfig(configFile)
			Expect(err).To(BeNil())
			filepath := config.ForeignSourceFile.Source.GetFilePath()
			err = exec.Command("rm", "-f", filepath).Run()
			Expect(err).To(BeNil())

			testutil.WriteDataToFileWithNewLine(filepath, messages)
			flag := testutil.WithArgument(testutil.EmptyFlag(), configFile)
			flag = testutil.WithQeof(flag)

			_, err = loader.Load(ctx, flag)
			Expect(err).To(BeNil())
			_, err = loader.Wait(ctx)
			Expect(err).To(BeNil())

			result := make([]int, 0)
			err = testdb.Select(&result, "SELECT count(*) from tbl_ext_fixedwidth;")
			Expect(err).To(BeNil())
			Expect(result[0]).To(Equal(numLines - 10 + 2))
		})
	})

	Describe("file load complex load", func() {
		It("decode binary format", func() {
			ctx, canl := context.WithTimeout(totalCtx, 5*time.Minute)
			defer canl()
			testhelper.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_1_column_text;")
			testhelper.AssertQueryRuns(testdb, "CREATE TABLE tbl_1_column_text(c1 text);")

			rand.New(rand.NewSource(time.Now().UnixNano()))
			size := 100 * 1024 * 1024 // 100MB
			data := make([]byte, size)
			_, _ = crand.Read(data)
			configFile := testutil.GetTestDataPath("end2end_file_binary_udf.yml")
			config, err := jobconfig.ParseConfig(configFile)
			Expect(err).To(BeNil())
			filepath := config.ForeignSourceFile.Source.GetFilePath()
			err = os.WriteFile(filepath, data, 0644)
			Expect(err).To(BeNil())
			flag := testutil.WithArgument(testutil.EmptyFlag(), configFile)
			flag = testutil.WithQeof(flag)
			_, err = loader.Load(ctx, flag)
			Expect(err).To(BeNil())
			output, err := loader.Wait(ctx)
			Expect(err).To(BeNil(), strings.Join(output[:], "\n"))
			result := make([]string, 0)
			err = testdb.Select(&result, "SELECT * from tbl_1_column_text;")
			Expect(err).To(BeNil())
			Expect(len(result)).To(Equal(1))
			m := md5.New()
			_, err = m.Write(data)
			Expect(err).To(BeNil())
			Expect(result[0]).To(Equal(hex.EncodeToString(m.Sum(nil))))
		})

		It("merge json format multiple rows from file into table, match columns with condition then update, otherwise insert with filter", func() {
			ctx, canl := context.WithTimeout(totalCtx, 1*time.Minute)
			defer canl()
			testhelper.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_3_columns;")
			testhelper.AssertQueryRuns(testdb, "CREATE TABLE tbl_3_columns(a int, b text, c int);")
			// insert exists data into target table
			// 1, aa, 2
			// 2, aa, 6
			testhelper.AssertQueryRuns(testdb, "INSERT INTO tbl_3_columns VALUES(1, 'aa', 2),(2, 'aa', 6);")
			// pre-generated test data using extension/avro_fmt/avro_dataconv, contains 4 json record
			// {"x": 1, "y": "aa", "z": 4}
			// {"x": 1, "y": "bb", "z": 3}
			// {"x": 10, "y": "bb", "z": 20}
			// {"x": 2, "y": "aa", "z": 5}

			// CONDTION a = 1
			// FILTER (value->>'x')::int < 10
			// MATCH a, b
			// Result should be:
			// 1, aa, 4 (updated)
			// 2, aa, 6 (not updated)

			datapath := testutil.GetTestDataPath("end2end_file_merge_avro_cond_filter.avro")
			configFile := testutil.GetTestDataPath("end2end_file_merge_avro_cond_filter.yml")
			config, err := jobconfig.ParseConfig(configFile)
			Expect(err).To(BeNil())
			data, err := os.ReadFile(datapath)
			Expect(err).To(BeNil())
			err = os.WriteFile(config.ForeignSourceFile.Source.GetFilePath(), data, 0666)
			Expect(err).To(BeNil())

			flag := testutil.WithArgument(testutil.EmptyFlag(), configFile)
			flag = testutil.WithQeof(flag)
			_, err = loader.Load(ctx, flag)
			Expect(err).To(BeNil())
			o, e := loader.Wait(ctx)
			Expect(e).To(BeNil(), strings.Join(o[:], "\n"))

			result := make([]int, 0)
			err = testdb.Select(&result, "SELECT c from tbl_3_columns where a = 1 and b = 'aa';")
			Expect(err).To(BeNil())
			//c is updated
			Expect(result[0]).To(Equal(4))
			result = result[:0]
			err = testdb.Select(&result, "SELECT c from tbl_3_columns where a = 1 and b = 'bb';")
			Expect(err).To(BeNil())
			//inserted row
			Expect(result[0]).To(Equal(3))
			result = make([]int, 0)
			err = testdb.Select(&result, "SELECT c from tbl_3_columns where a = 10 and b = 'bb';")
			Expect(err).To(BeNil())
			//not inserted, due to filter
			Expect(len(result)).To(Equal(0))
			result = result[:0]
			err = testdb.Select(&result, "SELECT c from tbl_3_columns where a = 2 and b = 'aa';")
			Expect(err).To(BeNil())
			//update condition is not matched, so c has not been updated
			Expect(result[0]).To(Equal(6))
		})

		It("load data with multiple json lines", func() {
			ctx, canl := context.WithTimeout(totalCtx, 1*time.Minute)
			defer canl()
			testhelper.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_3_columns;")
			testhelper.AssertQueryRuns(testdb, "CREATE TABLE tbl_3_columns(a int, b int, c int);")

			configFile := testutil.GetTestDataPath("end2end_file_jsonl.yml")
			_, err := jobconfig.ParseConfig(configFile)
			Expect(err).To(BeNil())

			dir := "/tmp/fileload_data"
			err = exec.Command("rm", "-rf", dir).Run()
			Expect(err).To(BeNil())
			_ = exec.Command("mkdir", dir).Run()
			numLines := 100
			messages := make([]string, numLines)
			for i := 0; i < numLines; i++ {
				messages[i] = fmt.Sprintf("{\"a\": %d, \"b\": %d, \"c\": %d}", i, i+1, i+2)
			}
			p := fmt.Sprintf("%s/jsonl100.csv", dir)
			for i := 0; i < numLines; i++ {
				testutil.WriteDataToFile(p, messages)
			}

			flag := testutil.WithArgument(testutil.EmptyFlag(), configFile)
			flag = testutil.WithQeof(flag)
			_, err = loader.Load(ctx, flag)
			Expect(err).To(BeNil())
			_, err = loader.Wait(ctx)
			Expect(err).To(BeNil())
			result := make([]int, 0)
			err = testdb.Select(&result, "SELECT count(*) from tbl_3_columns;")
			Expect(err).To(BeNil())
			Expect(result[0]).To(Equal(numLines))
		})

		It("load GBK-encoded data with multiple json lines", func() {
			ctx, canl := context.WithTimeout(totalCtx, 1*time.Minute)
			defer canl()
			testhelper.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_3_columns;")
			testhelper.AssertQueryRuns(testdb, "CREATE TABLE tbl_3_columns(a int, b int, c int);")

			configFile := testutil.GetTestDataPath("end2end_file_jsonl_GBK.yml")
			_, err := jobconfig.ParseConfig(configFile)
			Expect(err).To(BeNil())

			dir := "/tmp/fileload_data"
			err = exec.Command("rm", "-rf", dir).Run()
			Expect(err).To(BeNil())
			_ = exec.Command("mkdir", dir).Run()
			numLines := 100
			messages := make([]string, numLines)
			for i := 0; i < numLines; i++ {
				messages[i] = fmt.Sprintf("{\"一\": %d, \"二\": %d, \"三\": %d}", i, i+1, i+2)
			}
			p := fmt.Sprintf("%s/jsonl100.csv", dir)
			for i := 0; i < numLines; i++ {
				testutil.WriteDataToFileWithGBK(p, messages)
			}

			flag := testutil.WithArgument(testutil.EmptyFlag(), configFile)
			flag = testutil.WithQeof(flag)
			_, err = loader.Load(ctx, flag)
			Expect(err).To(BeNil())
			_, err = loader.Wait(ctx)
			Expect(err).To(BeNil())
			result := make([]int, 0)
			err = testdb.Select(&result, "SELECT count(*) from tbl_3_columns;")
			Expect(err).To(BeNil())
			Expect(result[0]).To(Equal(numLines))
		})

		It("use order column to ensure update order", func() {
			testhelper.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_with_seq;")
			testhelper.AssertQueryRuns(testdb, "CREATE TABLE tbl_with_seq(pk int, seq int, data text);")

			configFile := testutil.GetTestDataPath("end2end_file_merge_csv_order.yml")

			dir := "/tmp/orderdata"
			_ = os.RemoveAll(dir)
			_ = os.MkdirAll(dir, 0755)
			rand.New(rand.NewSource(time.Now().UnixNano()))

			// Run the same case multiple times.
			for n := 0; n < 10; n++ {
				testhelper.AssertQueryRuns(testdb, "TRUNCATE tbl_with_seq;INSERT INTO tbl_with_seq VALUES(1, 1, 'aa'),(2, 2, 'bb');")
				// Generate 200 files, one line each. This can ensure it spreads in to all segments
				// seq column is shuffled to test if update order is effective.
				lines := 200
				splits := 4
				seq := make([]int, lines)
				finalSeq := make([]int, splits)
				finalData := make([]string, splits)
				for i := range seq {
					seq[i] = i
				}
				rand.Shuffle(lines, func(i, j int) {
					seq[j], seq[i] = seq[i], seq[j]
				})

				for i := 0; i < lines; i++ {
					data := strconv.Itoa(i)
					filename := path.Join(dir, data)
					split := i % splits
					if finalSeq[split] < seq[i] {
						finalSeq[split] = seq[i]
						finalData[split] = data
					}
					content := fmt.Sprintf("%d,%d,%s", i%splits, seq[i], data)
					err := os.WriteFile(filename, []byte(content), 0644)
					Expect(err).To(BeNil())
				}
				flag := testutil.WithArgument(testutil.EmptyFlag(), configFile)
				ctx, canl := context.WithTimeout(totalCtx, 15*time.Second)
				defer canl()
				_, err := loader.Load(ctx, flag)
				Expect(err).To(BeNil())
				o, e := loader.Wait(ctx)
				Expect(e).To(BeNil(), strings.Join(o[:], "\n"))

				result := make([]struct {
					PK   int
					Seq  int
					Data string
				}, 0)
				err = testdb.Select(&result, "SELECT * FROM tbl_with_seq ORDER BY pk;")
				Expect(err).To(BeNil())

				for i := 0; i < splits; i++ {
					Expect(result[i].PK).To(Equal(i))
					Expect(result[i].Seq).To(Equal(finalSeq[i]))
					Expect(result[i].Data).To(Equal(finalData[i]))
				}
			}
		})

		It("use multiple order columns to ensure update order", func() {
			ctx, canl := context.WithTimeout(totalCtx, 1*time.Minute)
			defer canl()
			testhelper.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_with_2seq;")
			testhelper.AssertQueryRuns(testdb, "CREATE TABLE tbl_with_2seq(pk int, seq1 int, seq2 int, data text);")

			configFile := testutil.GetTestDataPath("end2end_file_merge_csv_order2.yml")

			dir := "/tmp/orderdata"
			_ = os.RemoveAll(dir)
			_ = os.MkdirAll(dir, 0755)
			rand.New(rand.NewSource(time.Now().UnixNano()))

			testhelper.AssertQueryRuns(testdb, "TRUNCATE tbl_with_2seq")
			testhelper.AssertQueryRuns(testdb, "INSERT INTO tbl_with_2seq VALUES(1,1,0,'aa'),(2,2,0,'bb');")
			// Generate 200 files, one line each. This can ensure it spreads in to all segments
			// seq column is shuffled to test if update order is effective.
			lines := 200
			splits := 4
			seq := make([]int, lines)
			finalSeq := make([]int, splits)
			finalData := make([]string, splits)
			for i := range seq {
				seq[i] = i
			}
			rand.Shuffle(lines, func(i, j int) {
				seq[j], seq[i] = seq[i], seq[j]
			})

			buf := &bytes.Buffer{}
			for i := 0; i < lines; i++ {
				data0 := strconv.Itoa(i)
				data1 := strconv.Itoa(lines + i)
				filename := path.Join(dir, data0)
				split := i % splits
				if finalSeq[split] < seq[i] {
					finalSeq[split] = seq[i]
					// data1 takes effect because seq2column is 1,
					// bigger than data0's value
					finalData[split] = data1
				}
				buf.Reset()
				fmt.Fprintf(buf, "%d,%d,0,%s\n", i%splits, seq[i], data0)
				fmt.Fprintf(buf, "%d,%d,1,%s", i%splits, seq[i], data1)

				err := os.WriteFile(filename, buf.Bytes(), 0644)
				Expect(err).To(BeNil())
			}

			flag := testutil.WithArgument(testutil.EmptyFlag(), configFile)
			_, err := loader.Load(ctx, flag)
			Expect(err).To(BeNil())
			o, e := loader.Wait(ctx)
			Expect(e).To(BeNil(), strings.Join(o[:], "\n"))

			result := make([]struct {
				PK   int
				Seq1 int
				Seq2 int
				Data string
			}, 0)
			err = testdb.Select(&result, "SELECT * FROM tbl_with_2seq ORDER BY pk;")
			Expect(err).To(BeNil())

			for i := 0; i < splits; i++ {
				Expect(result[i].PK).To(Equal(i))
				Expect(result[i].Seq1).To(Equal(finalSeq[i]))
				Expect(result[i].Seq2).To(Equal(1))
				Expect(result[i].Data).To(Equal(finalData[i]))
			}
		})

		table.DescribeTable("merge using order column, delete condition", func(filename string) {
			ctx, canl := context.WithTimeout(totalCtx, 1*time.Minute)
			defer canl()
			testhelper.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_with_seq;")
			testhelper.AssertQueryRuns(testdb, "CREATE TABLE tbl_with_seq(pk int, seq int, data text);")

			configFile := testutil.GetTestDataPath(filename)

			dir := "/tmp/orderdata"
			_ = os.RemoveAll(dir)
			_ = os.MkdirAll(dir, 0755)
			rand.New(rand.NewSource(time.Now().UnixNano()))

			testhelper.AssertQueryRuns(testdb, "INSERT INTO tbl_with_seq VALUES(1,0,'aa'),(2,0,'bb');")
			// Generate 200 files, one line each. This can ensure it spreads in to all segments
			// seq column is shuffled to test if update order is effective.

			lines := 200
			splits := 4
			seq := make([]int, lines)
			finalSeq := make([]int, splits)
			finalData := make([]string, splits)
			for i := range seq {
				seq[i] = i
			}
			rand.Shuffle(lines, func(i, j int) {
				seq[j], seq[i] = seq[i], seq[j]
			})

			for i := 0; i < lines; i++ {
				data := strconv.Itoa(i)
				filename := path.Join(dir, data)
				split := i % splits
				if finalSeq[split] < seq[i] {
					finalSeq[split] = seq[i]
					finalData[split] = data
				}
				// delete condition is split = 0
				content := fmt.Sprintf("%d,%d,%s,%d", i%splits, seq[i], data, split)
				err := os.WriteFile(filename, []byte(content), 0644)
				Expect(err).To(BeNil())
			}

			flag := testutil.WithArgument(testutil.EmptyFlag(), configFile)
			_, err := loader.Load(ctx, flag)
			Expect(err).To(BeNil())
			o, e := loader.Wait(ctx)
			Expect(e).To(BeNil(), strings.Join(o[:], "\n"))

			result := make([]struct {
				PK   int
				Seq  int
				Data string
			}, 0)
			err = testdb.Select(&result, "SELECT * FROM tbl_with_seq ORDER BY pk;")
			Expect(err).To(BeNil())

			// Split 0 is deleted, so only 3 rows in table
			Expect(len(result)).To(Equal(splits - 1))

			for i := 1; i < splits; i++ {
				Expect(result[i-1].PK).To(Equal(i))
				Expect(result[i-1].Data).To(Equal(finalData[i]))
			}
		},
			table.Entry("delete matching rows if condition is met", "end2end_file_merge_csv_order_delete.yml"),
			table.Entry("fast merge mode", "end2end_file_fast_merge_csv_order_delete.yml"),
		)

		table.DescribeTable("delete+insert/upsert with unique key", func(filename string) {
			// These cases will run at fast mode (DELETE+INSERT) in gpdb6,
			// at fast mode with upsert (UPSERT) in gpdb7, respectively.
			// The result must be the same.
			ctx, canl := context.WithTimeout(totalCtx, 1*time.Minute)
			defer canl()
			testhelper.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_with_key;")
			testhelper.AssertQueryRuns(testdb, "CREATE TABLE tbl_with_key(c1 int unique, c2 int, c3 text);")

			configFile := testutil.GetTestDataPath(filename)

			dir := "/tmp/orderdata"
			_ = os.RemoveAll(dir)
			_ = os.MkdirAll(dir, 0755)
			rand.New(rand.NewSource(time.Now().UnixNano()))

			// Generate 1 file contains 200 lines.
			var content string
			lines := 200
			for i := 0; i < lines; i++ {
				content = content + fmt.Sprintf("%d,%d,%s\n", i, i, "text")
			}
			// add additional 3 lines with same primary/unique key to trigger UPSERT/DELETE+INSERT test
			replines := 3
			for i := 0; i < replines; i++ {
				content = content + fmt.Sprintf("%d,%d,%s\n", i, i, "text")
			}
			datafilename := path.Join(dir, "test_key_upsert")
			err := os.WriteFile(datafilename, []byte(content), 0644)
			Expect(err).To(BeNil())

			flag := testutil.WithArgument(testutil.EmptyFlag(), configFile)
			_, err = loader.Load(ctx, flag)
			Expect(err).To(BeNil())
			o, e := loader.Wait(ctx)
			Expect(e).To(BeNil(), strings.Join(o[:], "\n"))

			result := make([]int, 0)
			err = testdb.Select(&result, "SELECT count(*) FROM tbl_with_key;")
			Expect(err).To(BeNil())

			Expect(result[0]).To(Equal(lines))

		},
			table.Entry("fast merge mode with upsert, V2", "end2end_file_upsert_single_key_v2.yml"),
			table.Entry("fast merge mode with upsert, V3", "end2end_file_upsert_single_key_v3.yml"),
		)

		table.DescribeTable("delete+insert/upsert with combined unique key", func(filename string) {
			// These cases will run at fast mode (DELETE+INSERT) in gpdb6,
			// at fast mode with upsert (UPSERT) in gpdb7, respectively.
			// The result must be the same.
			ctx, canl := context.WithTimeout(totalCtx, 1*time.Minute)
			defer canl()
			testhelper.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_with_combined_key;")
			testhelper.AssertQueryRuns(testdb, "CREATE TABLE tbl_with_combined_key(c1 int, c2 int, c3 text, unique(c1, c2));")

			configFile := testutil.GetTestDataPath(filename)

			dir := "/tmp/orderdata"
			_ = os.RemoveAll(dir)
			_ = os.MkdirAll(dir, 0755)

			// Generate 1 file contains 200 lines.
			var content string
			lines := 200
			for i := 0; i < lines; i++ {
				content = content + fmt.Sprintf("%d,%d,%s\n", i, i, "text")
			}
			// add additional 3 lines with same primary/unique key to trigger UPSERT/DELETE+INSERT test
			replines := 3
			for i := 0; i < replines; i++ {
				content = content + fmt.Sprintf("%d,%d,%s\n", i, i, "text")
			}
			datafilename := path.Join(dir, "test_combined_key_upsert")
			err := os.WriteFile(datafilename, []byte(content), 0644)
			Expect(err).To(BeNil())

			flag := testutil.WithArgument(testutil.EmptyFlag(), configFile)
			_, err = loader.Load(ctx, flag)
			Expect(err).To(BeNil())
			o, e := loader.Wait(ctx)
			Expect(e).To(BeNil(), strings.Join(o[:], "\n"))

			result := make([]int, 0)
			err = testdb.Select(&result, "SELECT count(*) FROM tbl_with_combined_key;")
			Expect(err).To(BeNil())

			Expect(result[0]).To(Equal(lines))

		},
			table.Entry("fast merge mode with upsert, combined unique key, V2", "end2end_file_upsert_combined_key_v2.yml"),
			table.Entry("fast merge mode with upsert, combined unique key, V3", "end2end_file_upsert_combined_key_v3.yml"),
		)

		It("insert row then delete the same row in one batch", func() {
			ctx, canl := context.WithTimeout(totalCtx, 1*time.Minute)
			defer canl()
			testhelper.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_with_seq;")
			testhelper.AssertQueryRuns(testdb, "CREATE TABLE tbl_with_seq(pk int, seq int, data text);")

			configFile := testutil.GetTestDataPath("end2end_file_merge_csv_order_delete.yml")

			dir := "/tmp/orderdata"
			_ = os.RemoveAll(dir)
			_ = os.MkdirAll(dir, 0755)
			rand.New(rand.NewSource(time.Now().UnixNano()))

			testhelper.AssertQueryRuns(testdb, "INSERT INTO tbl_with_seq VALUES(1,0,'aa'),(2,0,'bb');")
			f, err := os.Create(path.Join(dir, "0"))
			Expect(err).To(BeNil())
			fmt.Fprintln(f, "1,0,aa,0") //flag = 0, delete
			fmt.Fprintln(f, "2,1,cc,1") //flag = 1, exists in db, update
			fmt.Fprintln(f, "3,2,aa,1") //flag = 1, not exists in db, insert. Rank 2.
			fmt.Fprintln(f, "3,3,cc,0") //flag = 0, not exists in db, Rank 3 > 2, so 3 should be deleted.
			f.Close()

			flag := testutil.WithArgument(testutil.EmptyFlag(), configFile)
			_, err = loader.Load(ctx, flag)
			Expect(err).To(BeNil())
			o, err := loader.Wait(ctx)
			Expect(err).To(BeNil(), strings.Join(o[:], "\n"))

			result := make([]struct {
				PK   int
				Seq  int
				Data string
			}, 0)

			err = testdb.Select(&result, "SELECT * FROM tbl_with_seq ORDER BY pk;")
			Expect(err).To(BeNil())

			// Only row 2 in target table, row 1 is deleted, row 3 shouldn't exist.
			Expect(len(result)).To(Equal(1))
			Expect(result[0].PK).To(Equal(2))
			Expect(result[0].Seq).To(Equal(1))
			Expect(result[0].Data).To(Equal("cc"))
		})

		It("delete row then insert the same row in one batch", func() {
			ctx, canl := context.WithTimeout(totalCtx, 1*time.Minute)
			defer canl()
			testhelper.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_with_seq;")
			testhelper.AssertQueryRuns(testdb, "CREATE TABLE tbl_with_seq(pk int, seq int, data text);")

			configFile := testutil.GetTestDataPath("end2end_file_merge_csv_order_delete.yml")

			dir := "/tmp/orderdata"
			_ = os.RemoveAll(dir)
			_ = os.MkdirAll(dir, 0755)
			rand.New(rand.NewSource(time.Now().UnixNano()))

			testhelper.AssertQueryRuns(testdb, "INSERT INTO tbl_with_seq VALUES(1,0,'aa'),(2,0,'bb');")
			f, err := os.Create(path.Join(dir, "0"))
			Expect(err).To(BeNil())
			fmt.Fprintln(f, "1,0,aa,0") //flag = 0, delete.
			fmt.Fprintln(f, "1,1,cc,1") //flag = 1, not exists in db, insert. Equivalent to update.
			fmt.Fprintln(f, "3,2,aa,0") //flag = 0, not exists in db. Do nothing.
			fmt.Fprintln(f, "3,3,cc,1") //flag = 1, not exists in db, insert.
			f.Close()

			flag := testutil.WithArgument(testutil.EmptyFlag(), configFile)
			_, err = loader.Load(ctx, flag)
			Expect(err).To(BeNil())
			o, err := loader.Wait(ctx)
			Expect(err).To(BeNil(), strings.Join(o[:], "\n"))

			result := make([]struct {
				PK   int
				Seq  int
				Data string
			}, 0)

			err = testdb.Select(&result, "SELECT * FROM tbl_with_seq ORDER BY pk;")
			Expect(err).To(BeNil())

			// Row 1 is updated, Row 2 unchanged. Row 3 inserted.
			Expect(len(result)).To(Equal(3))

			Expect(result[0].PK).To(Equal(1))
			Expect(result[0].Seq).To(Equal(1))
			Expect(result[0].Data).To(Equal("cc"))

			Expect(result[1].PK).To(Equal(2))
			Expect(result[1].Seq).To(Equal(0))
			Expect(result[1].Data).To(Equal("bb"))

			Expect(result[2].PK).To(Equal(3))
			Expect(result[2].Seq).To(Equal(3))
			Expect(result[2].Data).To(Equal("cc"))
		})
	})

	Describe("meta column test", func() {
		It("single filename", func() {
			ctx, canl := context.WithTimeout(totalCtx, 1*time.Minute)
			defer canl()
			testhelper.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_text_path;")
			testhelper.AssertQueryRuns(testdb, "CREATE TABLE tbl_text_path(c1 text, c2 text);")
			rand.New(rand.NewSource(time.Now().UnixNano()))
			size := rand.Intn(128) + 1
			data := make([]byte, size)
			_, _ = crand.Read(data)
			configFile := testutil.GetTestDataPath("end2end_file_meta_column.yml")
			config, err := jobconfig.ParseConfig(configFile)
			Expect(err).To(BeNil())
			filepath := config.ForeignSourceFile.Source.GetFilePath()
			err = os.WriteFile(filepath, data, 0644)
			Expect(err).To(BeNil())
			flag := testutil.WithArgument(testutil.EmptyFlag(), configFile)
			flag = testutil.WithQeof(flag)
			_, err = loader.Load(ctx, flag)
			Expect(err).To(BeNil())
			_, err = loader.Wait(ctx)
			Expect(err).To(BeNil())
			result := []struct {
				C1 string
				C2 string
			}{}
			err = testdb.Select(&result, "SELECT * from tbl_text_path;")
			Expect(err).To(BeNil())
			Expect(len(result)).To(Equal(1))
			m := md5.New()
			_, err = m.Write(data)
			Expect(err).To(BeNil())
			Expect(result[0].C1).To(Equal(hex.EncodeToString(m.Sum(nil))))
			Expect(result[0].C2).To(Equal(filepath))
		})

		It("load big csv file", func() {
			ctx, canl := context.WithTimeout(totalCtx, 5*time.Minute)
			defer canl()
			testhelper.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_c1c2;")
			testhelper.AssertQueryRuns(testdb, "CREATE TABLE tbl_c1c2(c1 text, c2 text, c3 text);")

			dir := "/tmp/fileload_data/"
			filename := "/tmp/fileload_data/bigfile.csv"
			out, err := exec.Command("mkdir", "-p", dir).CombinedOutput()
			Expect(err).To(BeNil(), string(out))
			out, err = exec.Command("touch", filename).CombinedOutput()
			Expect(err).To(BeNil(), string(out))
			data := []string{"abcdefghijklmnopqrstuvwxyz", "abcdefghijklmnopqrstuvwxyz", "abcdefghijklmnopqrstuvwxyz"}
			file, err := os.Create(filename)
			Expect(err).To(BeNil())
			defer file.Close()
			w := csv.NewWriter(file)
			for i := 0; i < 1000000; i++ {
				err = w.Write(data)
				Expect(err).To(BeNil())
			}
			w.Flush()

			configFile := testutil.GetTestDataPath("end2end_file_big_csv.yml")
			flag := testutil.WithArgument(testutil.EmptyFlag(), configFile)
			flag = testutil.WithQeof(flag)
			_, err = loader.Load(ctx, flag)
			Expect(err).To(BeNil())
			_, err = loader.Wait(ctx)
			Expect(err).To(BeNil())

			result := make([]int, 0)
			err = testdb.Select(&result, "SELECT  count(*) from tbl_c1c2;")
			Expect(err).To(BeNil())
			Expect(result[0]).To(Equal(1000000))

		})

		It("load a folder of files with filenames", func() {
			ctx, canl := context.WithTimeout(totalCtx, 1*time.Minute)
			defer canl()
			testhelper.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_int_path;")
			testhelper.AssertQueryRuns(testdb, "CREATE TABLE tbl_int_path(c1 int, c2 text);")
			dir := "/tmp/fileload_data"
			err := exec.Command("rm", "-rf", dir).Run()
			Expect(err).To(BeNil())
			err = exec.Command("mkdir", dir).Run()
			Expect(err).To(BeNil())
			numFiles := 100
			filenames := make([]string, numFiles)
			for i := 0; i < numFiles; i++ {
				filenames[i] = fmt.Sprintf("%s/%d.csv", dir, i)
				buf := bytes.Buffer{}
				fmt.Fprintf(&buf, `{"data": %d}`, i)
				err = os.WriteFile(filenames[i], buf.Bytes(), 0644)
				Expect(err).To(BeNil())
			}

			configFile := testutil.GetTestDataPath("end2end_file_folder_meta.yml")
			flag := testutil.WithArgument(testutil.EmptyFlag(), configFile)
			flag = testutil.WithQeof(flag)
			_, err = loader.Load(ctx, flag)
			Expect(err).To(BeNil())
			_, err = loader.Wait(ctx)
			Expect(err).To(BeNil())
			result := []struct {
				C1 int
				C2 string
			}{}
			err = testdb.Select(&result, "SELECT * from tbl_int_path order by c1;")
			Expect(err).To(BeNil())
			Expect(len(result)).To(Equal(numFiles))
			for i, r := range result {
				Expect(r.C1).To(Equal(i))
				Expect(r.C2).To(Equal(filenames[i]))
			}
		})

		It("load a folder of files one file fail", func() {
			ctx, canl := context.WithTimeout(totalCtx, 1*time.Minute)
			defer canl()
			testhelper.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_int_path;")
			testhelper.AssertQueryRuns(testdb, "CREATE TABLE tbl_int_path(c1 int, c2 text);")
			dir := "/tmp/fileload_data"
			err := exec.Command("rm", "-rf", dir).Run()
			Expect(err).To(BeNil())
			err = exec.Command("mkdir", dir).Run()
			Expect(err).To(BeNil())
			numFiles := 5
			filenames := make([]string, numFiles)
			for i := 0; i < numFiles; i++ {
				filenames[i] = fmt.Sprintf("%s/%d.csv", dir, i)
				buf := bytes.Buffer{}
				fmt.Fprintf(&buf, `{"data": %d}`, i)
				err = os.WriteFile(filenames[i], buf.Bytes(), 0644)
				Expect(err).To(BeNil())
			}
			err = exec.Command("chmod", "-r", "/tmp/fileload_data/3.csv").Run()
			Expect(err).To(BeNil())

			configFile := testutil.GetTestDataPath("end2end_file_folder_meta.yml")
			flag := testutil.WithArgument(testutil.EmptyFlag(), configFile)
			flag = testutil.WithQeof(flag)
			_, err = loader.Load(ctx, flag)
			Expect(err).To(BeNil())
			output, _ := loader.Wait(ctx)
			Expect(output).To(testutil.MatchPattern("permission denied"))

			result := []struct {
				C1 int
				C2 string
			}{}
			err = testdb.Select(&result, "SELECT * from tbl_int_path order by c1;")
			Expect(err).To(BeNil())
			Expect(len(result)).To(Equal(0))
		})

		It("load a folder of large binary files", func() {
			ctx, canl := context.WithTimeout(totalCtx, 1*time.Minute)
			defer canl()
			testhelper.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_bytea_path;")
			testhelper.AssertQueryRuns(testdb, "CREATE TABLE tbl_bytea_path(c2 text, c1 bytea);")
			rand.New(rand.NewSource(time.Now().UnixNano()))

			folder := "/tmp/image"
			_ = os.RemoveAll(folder)
			_ = os.Mkdir(folder, 0755)
			numFiles := 10
			checksums := make(map[string]string)
			filesize := 10 << 20 // 10MB per file
			var err error
			for i := 0; i < numFiles; i++ {
				filename := path.Join(folder, fmt.Sprintf("%d.bin", i))
				data := make([]byte, filesize)
				_, _ = crand.Read(data)
				_ = os.WriteFile(filename, data, 0644)

				m := md5.New()
				_, _ = m.Write(data)
				checksums[filename] = hex.EncodeToString(m.Sum(nil))
			}
			configFile := testutil.GetTestDataPath("end2end_file_binary_udf_folder.yml")
			flag := testutil.WithArgument(testutil.EmptyFlag(), configFile)
			flag = testutil.WithQeof(flag)
			_, err = loader.Load(ctx, flag)
			Expect(err).To(BeNil())
			_, err = loader.Wait(ctx)
			Expect(err).To(BeNil())

			result := make([]struct {
				C1 string
				C2 string
			}, 0)
			err = testdb.Select(&result, "SELECT c2, md5(c1) as c1 from tbl_bytea_path;")
			Expect(err).To(BeNil())
			Expect(len(result)).To(Equal(numFiles))
			for _, r := range result {
				Expect(r.C1).To(Equal(checksums[r.C2]))
			}
		})

		It("merge data using filename as order column", func() {
			ctx, canl := context.WithTimeout(totalCtx, 1*time.Minute)
			defer canl()
			testhelper.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_int_int_path;")
			testhelper.AssertQueryRuns(testdb, "CREATE TABLE tbl_int_int_path(c1 int, c2 int, path text);")
			dir := "/tmp/fileload_data"
			err := exec.Command("rm", "-rf", dir).Run()
			Expect(err).To(BeNil())
			err = exec.Command("mkdir", dir).Run()
			Expect(err).To(BeNil())
			numFiles := 100
			filenames := make([]string, numFiles)
			lastIndex := make(map[int32]int)
			rd := rand.New(rand.NewSource(time.Now().UnixNano()))
			for i := 0; i < numFiles; i++ {
				filenames[i] = fmt.Sprintf("%s/%02d.csv", dir, i)
				buf := bytes.Buffer{}
				index := rd.Int31n(10)
				// Record the latest value for c2
				lastIndex[index] = i
				fmt.Fprintf(&buf, `{"data": %d, "value": %d}`, index, i)
				err = os.WriteFile(filenames[i], buf.Bytes(), 0644)
				Expect(err).To(BeNil())
			}

			configFile := testutil.GetTestDataPath("end2end_file_folder_meta_merge.yml")
			flag := testutil.WithArgument(testutil.EmptyFlag(), configFile)
			flag = testutil.WithQeof(flag)
			_, err = loader.Load(ctx, flag)
			Expect(err).To(BeNil())
			_, err = loader.Wait(ctx)
			Expect(err).To(BeNil())
			result := []struct {
				C1   int
				C2   int
				Path string
			}{}
			err = testdb.Select(&result, "SELECT * from tbl_int_int_path;")
			Expect(err).To(BeNil())
			// len(lastIndex) may be less than 10
			Expect(len(result)).To(Equal(len(lastIndex)))
			for _, r := range result {
				// Check if latest record is inserted
				Expect(r.C2).To(Equal(lastIndex[(int32)(r.C1)]))
			}
		})
	})

	Describe("custom formatter in file job", func() {
		It("custom formatter in file job", func() {
			ctx, canl := context.WithTimeout(totalCtx, 1*time.Minute)
			defer canl()
			testhelper.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_text;")
			testhelper.AssertQueryRuns(testdb, "CREATE TABLE tbl_text(c1 text);")
			configFile := testutil.GetTestDataPath("end2end_file_value_only_custom.yml")
			config, err := jobconfig.ParseConfig(configFile)
			Expect(err).To(BeNil())

			filename := config.ForeignSourceFile.Source.GetFilePath()
			err = exec.Command("rm", "-f", filename).Run()
			Expect(err).To(BeNil())

			str := "test message"
			f, err := os.Create(filename)
			Expect(err).To(BeNil())
			strlen := make([]byte, 4)
			binary.LittleEndian.PutUint32(strlen, uint32(len(str)))
			_, _ = f.Write(strlen)
			_, _ = f.WriteString(str)
			f.Close()

			flag := testutil.WithArgument(testutil.EmptyFlag(), configFile)
			flag = testutil.WithQeof(flag)
			_, err = loader.Load(ctx, flag)
			Expect(err).To(BeNil())
			_, err = loader.Wait(ctx)
			Expect(err).To(BeNil())
			result := make([]string, 0)
			err = testdb.Select(&result, "SELECT * from tbl_text;")
			Expect(err).To(BeNil())
			Expect(len(result)).To(Equal(1))
			Expect(result[0]).To(Equal(str))
		})
	})

	Describe("file job prepare and teardown task test", func() {
		BeforeEach(func() {
			testhelper.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_1_column_text;")
			testhelper.AssertQueryRuns(testdb, "CREATE TABLE tbl_1_column_text(c1 TEXT);")
			dir := "/tmp/fileload_data"
			err := exec.Command("rm", "-rf", dir).Run()
			Expect(err).To(BeNil())
			_ = exec.Command("mkdir", dir).Run()
			numLines := 30
			messages := make([]string, numLines)
			// Files with wrong data
			for i := 0; i < numLines; i++ {
				messages[i] = "abcdefghijklmnopqrstuvwxyz"
			}
			p := "/tmp/fileload_data/00.csv"
			testutil.WriteDataToFile(p, messages)
		})

		table.DescribeTable("execute correct prepare and teardown task test", func(filename string) {
			configFile := testutil.GetTestDataPath(filename)
			_, err := parse.OmniParseFileToJobConfig(configFile, nil)
			Expect(err).To(BeNil())
			cliCtx, canl := context.WithTimeout(context.Background(), time.Minute)
			defer canl()
			jobID := "PrepareTeardownTask"
			flags := testutil.WithArgument(testutil.EmptyFlag(), configFile)
			flags = testutil.WithJobName(flags, jobID)
			_, err = testutil.RunCliSubmit(cliCtx, flags)
			Expect(err).To(BeNil())
			flags = testutil.WithArgument(testutil.EmptyFlag(), jobID)
			_, err = testutil.RunCliStart(cliCtx, flags)
			Expect(err).To(BeNil())
			time.Sleep(time.Second * 1)
			result := make([]int, 0)
			err = testdb.Select(&result, "select count(*) from tbl_1_column_text where c1='correct_task_sql';")
			Expect(err).To(BeNil())
			Expect(result[0]).To(Equal(2))
		},
			table.Entry("correct prepare and teardown task config v2", "end2end_file_task_correct.yml"),
			table.Entry("correct prepare and teardown task config v3", "end2end_file_task_correct_v3.yml"),
		)

		table.DescribeTable("execute prepare task and job fail, no teardown task is executed", func(filename string) {
			testhelper.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_1_column_int;")
			testhelper.AssertQueryRuns(testdb, "CREATE TABLE tbl_1_column_int(c1 int);")
			ctx, canl := context.WithTimeout(totalCtx, time.Minute)
			defer canl()
			dir := "/tmp/fileload_data"
			err := exec.Command("rm", "-rf", dir).Run()
			Expect(err).To(BeNil())
			_ = exec.Command("mkdir", dir).Run()
			numLines := 30
			messages := make([]string, numLines)
			// Files with wrong data
			for i := 0; i < numLines; i++ {
				messages[i] = "abcdefghijklmnopqrstuvwxyz"
			}
			p := "/tmp/fileload_data/wrong_data.csv"
			testutil.WriteDataToFile(p, messages)

			configFile := testutil.GetTestDataPath(filename)
			flag := testutil.WithArgument(testutil.EmptyFlag(), configFile)
			flag = testutil.WithQeof(flag)
			_, _ = loader.Load(ctx, flag)
			outputs, err := loader.Wait(ctx)
			Expect(err).NotTo(BeNil(), outputs)

			// Prepare task is executed
			result := make([]int, 0)
			err = testdb.Select(&result, "SELECT count(*) from tbl_1_column_int where c1=1000;")
			Expect(err).To(BeNil())
			Expect(result[0]).To(Equal(1))

			// Teardown task will be executed
			result1 := make([]int, 0)
			err = testdb.Select(&result1, "SELECT count(*) from tbl_1_column_int where c1=2000;")
			Expect(err).To(BeNil())
			Expect(result1[0]).To(Equal(1))
		},
			table.Entry("execute prepare and job fail config v2", "end2end_file_task_correct_job_fail.yml"),
			table.Entry("execute prepare and job fail config v3", "end2end_file_task_correct_job_fail_v3.yml"),
		)

		table.DescribeTable("execute incorrect prepare task test", func(filename string) {
			_, canl := context.WithTimeout(totalCtx, time.Minute)
			defer canl()
			configFile := testutil.GetTestDataPath("end2end_file_task_incorrect_prepare.yml")
			_, output, err := testutil.GpsscliLoad(context.Background(), configFile)
			Expect(err).NotTo(BeNil())
			Expect(string(output)).To(ContainSubstring("relation \"not_exist_tbl\" does not exist"))
		},
			table.Entry("execute incorrect prepare task config v2", "end2end_file_task_incorrect_prepare.yml"),
			table.Entry("execute incorrect prepare task config v3", "end2end_file_task_incorrect_prepare_v3.yml"),
		)

		table.DescribeTable("execute incorrect teardown task test", func(filename string) {
			_, canl := context.WithTimeout(totalCtx, time.Minute)
			defer canl()
			configFile := testutil.GetTestDataPath("end2end_file_task_incorrect_teardown.yml")
			_, output, err := testutil.GpsscliLoad(context.Background(), configFile)
			Expect(err).NotTo(BeNil())
			Expect(string(output)).To(ContainSubstring("relation \"not_exist_tbl\" does not exist"))
		},
			table.Entry("execute incorrect teardown task config v2", "end2end_file_task_incorrect_teardown.yml"),
			table.Entry("execute incorrect teardown task config v3", "end2end_file_task_incorrect_teardown_v3.yml"),
		)
	})
})
