package end2end

import (
	"bytes"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	. "github.com/pivotal/gp-stream-server/kafkaload/end2end/test_utils"
	"github.com/pivotal/gp-stream-server/utils/testhelper"
)

var _ = Describe("gpsscli load command test", func() {

	Describe("gpsscli basic tests", func() {
		BeforeEach(func() {
			testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS tbl_1_column_text;")
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_1_column_text(c1 TEXT);")
			testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS tbl_1_column_int;")
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_1_column_int(c1 int);")
			DropHistoryTables(TestdbConn)
		})
		gpsscliLoadSuccess := func(partitionEnable bool) {
			configFile := GetConfigPath("simple_correct.yml")
			config := ParseConfigForTest(configFile)
			//send messages to kafka
			numLines := 1666
			testString := "test string"
			messages := make([]string, numLines)
			for j := 0; j < numLines; j++ {
				messages[j] = fmt.Sprintf("%s_%d", testString, j)
			}
			KafkaWriteMessages(messages, config)
			var command *exec.Cmd
			if partitionEnable {
				command = exec.Command(GetCliPath(), "load", "--quit-at-eof", "--partition", configFile)
			} else {
				command = exec.Command(GetCliPath(), "load", "--quit-at-eof", configFile)
			}
			output, err := command.CombinedOutput()
			Expect(err).To(BeNil())
			gplog.Debug(string(output))
			if partitionEnable {
				Expect(strings.Contains(string(output), "PartitionID")).To(BeTrue())
			} else {
				Expect(strings.Contains(string(output), "MsgNum") &&
					strings.Contains(string(output), "MsgSize")).To(BeTrue())
			}
			Expect(strings.Contains(string(output), "stopped normally")).To(BeTrue())
			result := make([]int, 0)
			TestdbConn.Select(&result, fmt.Sprintf("SELECT count(*) from tbl_1_column_text where c1 like '%%%s%%';", testString))
			Expect(result[0]).To(Equal(numLines))
		}
		It("gpsscli load success with partition enable", func() {
			gpsscliLoadSuccess(true)
		})
		It("gpsscli load success with partition disable", func() {
			gpsscliLoadSuccess(false)
		})

		gpsscliLoadOneTuple := func(partitionEnable bool) {
			configFile := GetConfigPath("simple_correct.yml")
			config := ParseConfigForTest(configFile)
			//send messages to kafka
			KafkaWriteMessages([]string{"test"}, config)
			var command *exec.Cmd
			if partitionEnable {
				command = exec.Command(GetCliPath(), "load", "--quit-at-eof", "--partition", configFile)
			} else {
				command = exec.Command(GetCliPath(), "load", "--quit-at-eof", configFile)
			}
			output, err := command.CombinedOutput()
			Expect(err).To(BeNil())
			gplog.Debug(string(output))
			if partitionEnable {
				Expect(strings.Contains(string(output), "PartitionID")).To(BeTrue())
			} else {
				Expect(strings.Contains(string(output), "MsgNum") &&
					strings.Contains(string(output), "MsgSize")).To(BeTrue())
			}
			Expect(strings.Contains(string(output), "stopped normally")).To(BeTrue())
			result := make([]int, 0)
			TestdbConn.Select(&result, fmt.Sprintf("SELECT count(*) from tbl_1_column_text;"))
			Expect(result[0]).To(Equal(1))
		}
		It("gpsscli load one tuple with partition enable", func() {
			gpsscliLoadOneTuple(true)
		})
		It("gpsscli load one tuple with partition disable", func() {
			gpsscliLoadOneTuple(false)
		})

		gpsscliLoadZeroTuple := func(partitionEnable bool) {
			configFile := GetConfigPath("simple_correct.yml")
			config := ParseConfigForTest(configFile)
			//send messages to kafka
			KafkaWriteMessages([]string{}, config)
			var command *exec.Cmd
			if partitionEnable {
				command = exec.Command(GetCliPath(), "load", "--quit-at-eof", "--partition", configFile)
			} else {
				command = exec.Command(GetCliPath(), "load", "--quit-at-eof", configFile)
			}
			output, err := command.CombinedOutput()
			Expect(err).To(BeNil())
			gplog.Debug(string(output))
			if partitionEnable {
				Expect(strings.Contains(string(output), "PartitionID")).To(BeTrue())
			} else {
				Expect(strings.Contains(string(output), "MsgNum") &&
					strings.Contains(string(output), "MsgSize")).To(BeTrue())
			}
			Expect(strings.Contains(string(output), "stopped normally")).To(BeTrue())
			result := make([]int, 0)
			TestdbConn.Select(&result, fmt.Sprintf("SELECT count(*) from tbl_1_column_text;"))
			Expect(result[0]).To(Equal(0))
		}
		It("gpsscli load zero tuple with partition enable", func() {
			gpsscliLoadZeroTuple(true)
		})
		It("gpsscli load zero tuple with partition disable", func() {
			gpsscliLoadZeroTuple(false)
		})
		It("gpsscli load failed due to wrong config", func() {
			configFile := GetConfigPath("end2end_test_invalid_formatter.yml")
			command := exec.Command(GetCliPath(), "load", "--quit-at-eof", "--partition", configFile)
			output, err := command.CombinedOutput()
			Expect(err).NotTo(BeNil())
			Expect(string(output)).To(ContainSubstring("formatter is not supported"))
		})

		It("gpsscli load fail at batch 0", func() {
			configFile := GetConfigPath("simple_correct_int.yml")
			config := ParseConfigForTest(configFile)
			//send messages to kafka
			numLines := 50
			testString := "test string"
			messages := make([]string, numLines)
			for j := 0; j < numLines; j++ {
				messages[j] = fmt.Sprintf("%s_%d", testString, j)
			}
			KafkaWriteMessages(messages, config)

			command := exec.Command(GetCliPath(), "load", "--quit-at-eof", "--partition", configFile)

			output, err := command.CombinedOutput()
			gplog.Debug(string(output))
			Expect(err).NotTo(BeNil())
			Expect(strings.Contains(string(output), "stopped with error")).To(BeTrue())
			result := make([]int, 0)
			TestdbConn.Select(&result, fmt.Sprintf("SELECT count(*) from tbl_1_column_int;"))
			Expect(result[0]).To(Equal(0))
		})

		It("gpsscli load fail after some batches", func() {
			configFile := GetConfigPath("simple_correct_int.yml")
			config := ParseConfigForTest(configFile)
			//send messages to kafka
			numLines := 2000
			testString := "test string"
			messages := make([]string, 2*numLines)
			j := 0

			for ; j < numLines; j++ {
				messages[j] = fmt.Sprintf("%d", j)
			}

			for ; j < 2*numLines; j++ {
				messages[j] = fmt.Sprintf("%s_%d", testString, j)
			}
			KafkaWriteMessages(messages, config)

			command := exec.Command(GetCliPath(), "load", "--quit-at-eof", "--partition", configFile)

			output, err := command.CombinedOutput()
			gplog.Debug(string(output))
			Expect(err).NotTo(BeNil())
			Expect(string(output)).To(ContainSubstring("stopped with error"))
			result := make([]int, 0)
			TestdbConn.Select(&result, fmt.Sprintf("SELECT count(*) from tbl_1_column_int;"))
			Expect(result[0] > 0).To(BeTrue())

		})

		It("gpsscli load fail before batch 0", func() {
			testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS tbl_1_column_text;")
			configFile := GetConfigPath("simple_correct.yml")
			command := exec.Command(GetCliPath(), "load", "--quit-at-eof", "--partition", configFile)
			output, err := command.CombinedOutput()
			gplog.Debug(string(output))
			Expect(err).NotTo(BeNil())
		})

		It("gpsscli load stop successfully", func() {
			configFile := GetConfigPath("simple_correct.yml")
			config := ParseConfigForTest(configFile)
			//send messages to kafka
			numLines := 5500
			testString := "test string"
			messages := make([]string, numLines)
			j := 0

			for ; j < numLines; j++ {
				messages[j] = fmt.Sprintf("%s_%d", testString, j)
			}
			KafkaWriteMessages(messages, config)
			//start gpsscli load
			command := exec.Command(GetCliPath(), "load", "--name", "gpsscli_load_test", "--partition", configFile)
			var b bytes.Buffer
			command.Stdout = &b
			command.Stderr = &b
			err := command.Start()
			Expect(err).To(BeNil())
			time.Sleep(6 * time.Second)
			//stop the job
			commandStop := exec.Command(GetCliPath(), "stop", "gpsscli_load_test")
			_, err = commandStop.CombinedOutput()
			Expect(err).To(BeNil())
			//wait gpsscli load to finish
			err = command.Wait()
			Expect(err).To(BeNil())
			output := string(b.Bytes())
			gplog.Debug(output)
			Expect(strings.Contains(output, "stopped normally")).To(BeTrue())
			result := make([]int, 0)
			TestdbConn.Select(&result, fmt.Sprintf("SELECT count(*) from tbl_1_column_text;"))
			Expect(result[0] > 0).To(BeTrue())
		})
	})

	Describe("gpsscli load flag tests", func() {
		BeforeEach(func() {
			testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS tbl_1_column_text;")
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_1_column_text(c1 TEXT);")
			testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS tbl_1_column_int;")
			DropHistoryTables(TestdbConn)
		})
		//test case is the same as the case in reuse_ext_table_test.go
		It("gpsscli load with no-reuse", func() {
			configFile := GetConfigPath("simple_correct.yml")
			config := ParseConfigForTest(configFile)

			KafkaWriteMessages([]string{"test"}, config)
			command := exec.Command(GetCliPath(), "load", "--quit-at-eof", "--partition", configFile)
			out, err := command.CombinedOutput()
			gplog.Debug(string(out))
			Expect(err).To(BeNil())
			//gpsscli load run another job which will reuse the external table and export error
			testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS tbl_1_column_text")
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_1_column_text(c2 int);")
			KafkaWriteMessages([]string{"1"}, config)
			command = exec.Command(GetCliPath(), "load", "--quit-at-eof", "--no-reuse", "--partition", configFile)
			output, err := command.CombinedOutput()
			gplog.Debug(string(output))
			Expect(err).To(BeNil())
			result := make([]int, 0)
			TestdbConn.Select(&result, fmt.Sprintf("SELECT count(*) from tbl_1_column_text;"))
			Expect(result[0]).To(Equal(1))

			//reset the external table
			testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS tbl_1_column_text")
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_1_column_text(c1 text);")
			_, err = Loader.KafkaLoaderEndEOF(configFile, NoReuse())
			Expect(err).To(BeNil())
		})
	})
})
