package end2end

import (
	"bytes"
	"fmt"
	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/greenplum-db/gp-common-go-libs/testhelper"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/common/kafkaconfig"
	"os/exec"
	"strings"
	"time"
)

var _ = Describe("gpsscli load command test", func() {
	BeforeEach(func() {
		testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP TABLE IF EXISTS tbl_1_column_text;")
		testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP TABLE IF EXISTS tbl_1_column_int;")
		DropHistoryTables(testdbConn.Connection())
	})

	It("gpsscli load success", func() {
		testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 TEXT);")
		configFile := getConfigPath("simple_correct.yml")
		config := kafkaconfig.ParseConfig(configFile)
		//send messages to kafka
		numLines := 1666
		testString := "test string"
		messages := make([]string, numLines)
		for j := 0; j < numLines; j++ {
			messages[j] = fmt.Sprintf("%s_%d", testString, j)
		}
		KafkaWriteMessages(messages, config)
		command := exec.Command(GpsscliPath, "load", "--quit-at-eof", configFile)
		output, err := command.CombinedOutput()
		Expect(err).To(BeNil())
		gplog.Debug(string(output))
		Expect(strings.Contains(string(output), "PartitionID")).To(BeTrue())
		Expect(strings.Contains(string(output), "stopped normally")).To(BeTrue())
		result := make([]int, 0)
		testdbConn.Connection().Select(&result, fmt.Sprintf("SELECT count(*) from tbl_1_column_text where c1 like '%%%s%%';", testString))
		Expect(result[0]).To(Equal(numLines))
	})

	It("gpsscli load one tuple", func() {
		testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 TEXT);")
		configFile := getConfigPath("simple_correct.yml")
		config := kafkaconfig.ParseConfig(configFile)
		//send messages to kafka
		KafkaWriteMessages([]string{"test"}, config)
		command := exec.Command(GpsscliPath, "load", "--quit-at-eof", configFile)
		output, err := command.CombinedOutput()
		Expect(err).To(BeNil())
		gplog.Debug(string(output))
		Expect(strings.Contains(string(output), "PartitionID")).To(BeTrue())
		Expect(strings.Contains(string(output), "stopped normally")).To(BeTrue())
		result := make([]int, 0)
		testdbConn.Connection().Select(&result, fmt.Sprintf("SELECT count(*) from tbl_1_column_text;"))
		Expect(result[0]).To(Equal(1))
	})

	It("gpsscli load zero tuple", func() {
		testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 TEXT);")
		configFile := getConfigPath("simple_correct.yml")
		config := kafkaconfig.ParseConfig(configFile)
		//send messages to kafka
		KafkaWriteMessages([]string{}, config)
		command := exec.Command(GpsscliPath, "load", "--quit-at-eof", configFile)
		output, err := command.CombinedOutput()
		Expect(err).To(BeNil())
		gplog.Debug(string(output))
		Expect(strings.Contains(string(output), "PartitionID")).To(BeTrue())
		Expect(strings.Contains(string(output), "stopped normally")).To(BeTrue())
		result := make([]int, 0)
		testdbConn.Connection().Select(&result, fmt.Sprintf("SELECT count(*) from tbl_1_column_text;"))
		Expect(result[0]).To(Equal(0))
	})

	It("gpsscli load fail at batch 0", func() {
		testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_1_column_int(c1 int);")
		configFile := getConfigPath("simple_correct_int.yml")
		config := kafkaconfig.ParseConfig(configFile)
		//send messages to kafka
		numLines := 50
		testString := "test string"
		messages := make([]string, numLines)
		for j := 0; j < numLines; j++ {
			messages[j] = fmt.Sprintf("%s_%d", testString, j)
		}
		KafkaWriteMessages(messages, config)

		command := exec.Command(GpsscliPath, "load", "--quit-at-eof", configFile)

		output, err := command.CombinedOutput()
		Expect(err).To(BeNil())
		gplog.Debug(string(output))
		Expect(strings.Contains(string(output), "stopped with error")).To(BeTrue())
		result := make([]int, 0)
		testdbConn.Connection().Select(&result, fmt.Sprintf("SELECT count(*) from tbl_1_column_int;"))
		Expect(result[0]).To(Equal(0))
	})

	It("gpsscli load fail after some batches", func() {
		testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_1_column_int(c1 int);")
		configFile := getConfigPath("simple_correct_int.yml")
		config := kafkaconfig.ParseConfig(configFile)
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

		command := exec.Command(GpsscliPath, "load", "--quit-at-eof", configFile)

		output, err := command.CombinedOutput()
		Expect(err).To(BeNil())
		gplog.Debug(string(output))
		Expect(strings.Contains(string(output), "stopped with error")).To(BeTrue())
		result := make([]int, 0)
		testdbConn.Connection().Select(&result, fmt.Sprintf("SELECT count(*) from tbl_1_column_int;"))
		Expect(result[0] > 0).To(BeTrue())

	})

	It("gpsscli load fail before batch 0", func() {
		configFile := getConfigPath("simple_correct.yml")
		command := exec.Command(GpsscliPath, "load", "--quit-at-eof", configFile)
		output, err := command.CombinedOutput()
		Expect(err).NotTo(BeNil())
		gplog.Debug(string(output))
	})

	It("gpsscli load stop successfully", func() {
		testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 text);")
		configFile := getConfigPath("simple_correct.yml")
		config := kafkaconfig.ParseConfig(configFile)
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
		command := exec.Command(GpsscliPath, "load", "--name", "gpsscli_load_test", configFile)
		var b bytes.Buffer
		command.Stdout = &b
		command.Stderr = &b
		err := command.Start()
		Expect(err).To(BeNil())
		time.Sleep(2 * time.Second)
		//stop the job
		commandStop := exec.Command(GpsscliPath, "stop", "gpsscli_load_test")
		_, err = commandStop.CombinedOutput()
		Expect(err).To(BeNil())
		//wait gpsscli load to finish
		err = command.Wait()
		Expect(err).To(BeNil())
		output := string(b.Bytes())
		gplog.Debug(output)
		Expect(strings.Contains(output, "stopped normally")).To(BeTrue())
		result := make([]int, 0)
		testdbConn.Connection().Select(&result, fmt.Sprintf("SELECT count(*) from tbl_1_column_text;"))
		Expect(result[0] > 0).To(BeTrue())
	})
})
