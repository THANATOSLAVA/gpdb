package gpkafka_test

import (
	"context"
	"fmt"
	"github.com/pivotal/gp-stream-server/cmd/e2e/testutil"
	"io/ioutil"
	"net/http"
	"os"
	"os/exec"
	"time"

	"github.com/confluentinc/confluent-kafka-go/kafka"
	"github.com/greenplum-db/gp-common-go-libs/operating"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/cmd"
	tutil "github.com/pivotal/gp-stream-server/kafkaload/end2end/test_utils"
	"github.com/pivotal/gp-stream-server/utils/testhelper"
)

var _ = Describe("gpkafka load", func() {
	Describe("normal tests", func() {
		BeforeEach(func() {
			testhelper.AssertQueryRuns(testdbConn, "DROP TABLE IF EXISTS tbl_1_column_text;")
			tutil.DropHistoryTables(testdbConn)
		})

		It("load multiple lines of data from kafka to GPDB", func() {
			numLines := 2500
			testString := "test string"
			testhelper.AssertQueryRuns(testdbConn, "CREATE TABLE tbl_1_column_text(c1 TEXT);")
			configFile := getConfigPath("simple_correct.yml")
			config := tutil.ParseConfigForTest(configFile)
			messages := genMessages(0, numLines)
			tutil.KafkaWriteMessages(messages, config)
			output, err := gpkafkaLoaderEndEOF(configFile)
			Expect(err).Should(BeNil(), output)
			result := make([]int, 0)
			err = testdbConn.Select(&result, fmt.Sprintf("SELECT count(*) from tbl_1_column_text where c1 like '%%%s%%';", testString))
			Expect(err).Should(BeNil())
			Expect(result[0]).To(Equal(numLines))
		})

		It("there are properties in config file", func() {
			numLines := 2500
			testString := "test string"
			testhelper.AssertQueryRuns(testdbConn, "CREATE TABLE tbl_1_column_text(c1 TEXT);")
			configFile := getConfigPath("simple_correct_with_properties.yml")
			//originConfig is the original config file without properties
			originConfig := getConfigPath("simple_correct.yml")
			config := tutil.ParseConfigForTest(originConfig)
			messages := genMessages(0, numLines)
			tutil.KafkaWriteMessages(messages, config)
			output, err := gpkafkaLoaderArgsEOF([]string{"load", "--quit-at-eof", "-p", "dbhost=localhost", "-p", "topic=test1", configFile})
			Expect(err).Should(BeNil(), output)
			result := make([]int, 0)
			err = testdbConn.Select(&result, fmt.Sprintf("SELECT count(*) from tbl_1_column_text where c1 like '%%%s%%';", testString))
			Expect(err).Should(BeNil())
			Expect(result[0]).To(Equal(numLines))
		})
	})
	Describe("error test", func() {
		It("gpkafka should report error if job can't start normally", func() {
			configFile := getConfigPath("invalid_db_port.yml")
			output, err := gpkafkaLoaderArgsEOF([]string{"load", configFile})
			Expect(err).ShouldNot(Succeed())
			Expect(output).To(ContainSubstring("connect: connection refused"))
		})
	})

	Describe("log dir test", func() {
		It("gpkafka load log to /tmp", func() {
			var gpkafkaLogDir = "/tmp/gpkafka/"
			os.Remove(gpkafkaLogDir)
			err := os.MkdirAll(gpkafkaLogDir, 0755)
			Expect(err).Should(BeNil())
			configFile := getConfigPath("simple_correct.yml")
			_, err = gpkafkaLoaderLogDirEndEOF(configFile, gpkafkaLogDir)
			fatalOnError(err)
			timestamp := operating.System.Now().Format(gpss.DateTimeStampForLogger[:8])
			fileNamePrefix := gpss.ProgramNameGpkafka + "_" + timestamp
			Expect(testutil.HasFileWithPrefix(gpkafkaLogDir, fileNamePrefix)).To(BeTrue())
		})
	})

	Describe("stops after receiving Ctrl+C", func() {
		BeforeEach(func() {
			testhelper.AssertQueryRuns(testdbConn, "DROP TABLE IF EXISTS tbl_1_column_text;")
			testhelper.AssertQueryRuns(testdbConn, "DROP TABLE IF EXISTS gpkafka_tbl_1_column_text_b1dbe41a07afee9cdafd47018f70b783;")
		})

		It("exits after receiving Ctrl+C and print message", func() {
			testhelper.AssertQueryRuns(testdbConn, "CREATE TABLE tbl_1_column_text(c1 TEXT);")
			configFile := getConfigPath("simple_correct_2_parts.yml")
			config := tutil.ParseConfigForTest(configFile)
			source := &config.Source
			tutil.TruncateTopic(source.Brokers, source.Topic, []int32{0, 1})
			message := "test string"
			for i := 0; i < len(partitions); i++ {
				tutil.WriteToTopic([]string{message}, source.Brokers, source.Topic, int32(i), kafka.OffsetBeginning)
			}
			ctx, canl := context.WithTimeout(context.Background(), 60*time.Second)
			defer canl()
			cmdLoad, output := gpkafkaLoader(ctx, configFile)
			_ = cmdLoad.Process.Signal(os.Interrupt) // ctrl+c by user
			result, err := ioutil.ReadAll(output)
			fatalOnError(err)
			Expect(string(result)).To(ContainSubstring(cmd.MessageGpkafkaStoppedByUser))
			err = cmdLoad.Wait()
			if exitErr, ok := err.(*exec.ExitError); !(ok && exitErr.ExitCode() == 1) {
				fatalOnError(err)
			}
		})
	})

	Describe("gpkafka load SIGINT and resume", func() {
		BeforeEach(func() {
			testhelper.AssertQueryRuns(testdbConn, "DROP TABLE IF EXISTS tbl_1_column_text;")
			tutil.DropHistoryTables(testdbConn)
		})
		It("gpkafka load resumes successfully when job was aborted with ctrl+c by user", func() {
			numLines := 999
			testhelper.AssertQueryRuns(testdbConn, "CREATE TABLE tbl_1_column_text(c1 TEXT);")
			configFile := getConfigPath("end2end_test_multi_partitions.yml")
			config := tutil.ParseConfigForTest(configFile)
			source := &config.Source
			tutil.TruncateTopic(source.Brokers, source.Topic, partitions)
			//writePartitions := 2
			for _, partition := range partitions {
				messages := genMessages(int(partition), numLines)
				tutil.WriteToTopic(messages, source.Brokers, source.Topic, partition, kafka.OffsetBeginning)
			}
			ctx, canl := context.WithCancel(context.Background())
			cmd, _ := gpkafkaLoader(ctx, configFile)
			canl()
			_ = cmd.Wait()

			// In repeatable testings, we found that the connection created by gpkafka could not be freed immediately.
			// So, we wait for it, normally not longer that 1 second is enough, we set to 2 second for safety.
			time.Sleep(2 * time.Second)

			//resume job
			secondNumLines := 1
			for _, partition := range partitions {
				messages := genMessages(int(partition), secondNumLines)
				tutil.WriteToTopic(messages, source.Brokers, source.Topic, partition, kafka.OffsetBeginning)
			}
			s, err := gpkafkaLoaderEndEOF(configFile)
			Expect(err).To(BeNil(), s)
			htp := config.NewDefaultHistoryTableProvider()
			historyTable := htp.GetHistoryTable()

			var result []int
			// check by partition
			for _, partition := range partitions {
				result = make([]int, 0)
				sql := fmt.Sprintf("select max(endoffset) - min(beginoffset) from %s where partitionid = %d", historyTable, partition)
				err = testdbConn.Select(&result, sql)
				Expect(err).To(BeNil())
				Expect(result[0]).To(Equal(numLines + secondNumLines))
			}
			// check total
			result = make([]int, 0)
			err = testdbConn.Select(&result, "SELECT count(*) from tbl_1_column_text;")
			Expect(err).To(BeNil())
			Expect(result[0]).To(Equal((numLines + secondNumLines) * 2))
		})
	})
	Describe("gpss config tests", func() {
		BeforeEach(func() {
			testhelper.AssertQueryRuns(testdbConn, "DROP TABLE IF EXISTS tbl_1_column_text;")
			tutil.DropHistoryTables(testdbConn)
		})

		It("gpkafka load should fail, if gpss config is invalid", func() {
			testhelper.AssertQueryRuns(testdbConn, "CREATE TABLE tbl_1_column_text(c1 TEXT);")
			configFile := getConfigPath("simple_correct_2_parts.yml")
			gpssConfig := getConfigPath("gpss_invalid.json")
			output, err := gpkafkaLoaderEndEOFWithGpssConfig(configFile, gpssConfig)
			Expect(err).ShouldNot(BeNil())
			Expect(string(output)).To(ContainSubstring(cmd.MessageParseGpssConfigFailed))
		})
		It("gpkafka load should fail, if there is a runing process with the same gpfdist port in config", func() {
			testhelper.AssertQueryRuns(testdbConn, "CREATE TABLE tbl_1_column_text(c1 TEXT);")
			configFile := getConfigPath("simple_correct_2_parts.yml")
			gpssConfig := getConfigPath("gpfdist_8090.json")

			ctx, canl := context.WithCancel(context.Background())
			cmdLoad, _ := gpkafkaLoaderWithGpssConfig(ctx, configFile, gpssConfig)
			defer func() {
				canl()
				_ = cmdLoad.Wait()
			}()
			configFile = getConfigPath("simple_correct.yml")
			output, err := gpkafkaLoaderEndEOFWithGpssConfig(configFile, gpssConfig)
			Expect(err).ShouldNot(BeNil())
			Expect(string(output)).To(ContainSubstring(cmd.MessageJobServerStartFailed))
		})
		It("gpkafka load should succeed, if there is a runing process with the diff gpfdist port in config", func() {
			numLines := 2500
			testString := "test string"
			testhelper.AssertQueryRuns(testdbConn, "CREATE TABLE tbl_1_column_text(c1 TEXT);")
			configFile := getConfigPath("simple_correct_2_parts.yml")
			gpssConfig := getConfigPath("gpfdist_8090.json")
			config := tutil.ParseConfigForTest(configFile)
			source := &config.Source
			tutil.TruncateTopic(source.Brokers, source.Topic, []int32{0, 1})
			ctx, canl := context.WithCancel(context.Background())
			cmd, _ := gpkafkaLoaderWithGpssConfig(ctx, configFile, gpssConfig)
			defer func() {
				canl()
				_ = cmd.Wait()
			}()
			configFile = getConfigPath("simple_correct.yml")
			gpssConfig = getConfigPath("gpfdist_8091.json")
			config = tutil.ParseConfigForTest(configFile)
			messages := genMessages(0, numLines)
			tutil.KafkaWriteMessages(messages, config)
			_, err := gpkafkaLoaderEndEOFWithGpssConfig(configFile, gpssConfig)
			Expect(err).Should(BeNil())
			result := make([]int, 0)
			err = testdbConn.Select(&result, fmt.Sprintf("SELECT count(*) from tbl_1_column_text where c1 like '%%%s%%';", testString))
			Expect(err).To(BeNil())
			Expect(result[0]).To(Equal(numLines))
		})
		It("gpkafka load should succeed, if there is a runing process with the diff gpfdist port in cmd line", func() {
			numLines := 2500
			testString := "test string"
			testhelper.AssertQueryRuns(testdbConn, "CREATE TABLE tbl_1_column_text(c1 TEXT);")
			configFile := getConfigPath("simple_correct_2_parts.yml")
			config := tutil.ParseConfigForTest(configFile)
			gpssConfig := getConfigPath("gpfdist_8090.json")
			source := &config.Source
			tutil.TruncateTopic(source.Brokers, source.Topic, []int32{0, 1})
			ctx, canl := context.WithCancel(context.Background())
			cmd, _ := gpkafkaLoaderWithGpssConfig(ctx, configFile, gpssConfig)
			defer func() {
				canl()
				_ = cmd.Wait()
			}()
			configFile = getConfigPath("simple_correct.yml")
			gpssConfig = getConfigPath("gpfdist_8090.json")
			config = tutil.ParseConfigForTest(configFile)
			messages := genMessages(0, numLines)
			tutil.KafkaWriteMessages(messages, config)
			args := []string{
				"load",
				"--quit-at-eof",
				configFile,
				"--config", gpssConfig,
				"--gpfdist-port", "8091"}
			_, err := gpkafkaLoaderArgsEOF(args)
			Expect(err).Should(BeNil())
			result := make([]int, 0)
			err = testdbConn.Select(&result, fmt.Sprintf("SELECT count(*) from tbl_1_column_text where c1 like '%%%s%%';", testString))
			Expect(err).To(BeNil())
			Expect(result[0]).To(Equal(numLines))
		})
		It("gpkafka should listen debug port, if there is a debug port config in gpss.json", func() {
			testhelper.AssertQueryRuns(testdbConn, "CREATE TABLE tbl_1_column_text(c1 TEXT);")
			configFile := getConfigPath("simple_correct.yml")
			gpssConfig := getConfigPath("gpfdist_8090_with_debug_port.json")

			ctx, canl := context.WithCancel(context.Background())
			cmd, _ := gpkafkaLoaderWithGpssConfig(ctx, configFile, gpssConfig)
			defer func() {
				canl()
				_ = cmd.Wait()
			}()
			resp, err := http.Get("http://127.0.0.1:9999/debug/pprof/")
			Expect(err).To(BeNil())
			defer resp.Body.Close()
			Expect(resp.StatusCode).To(Equal(200))
		})
	})
})
