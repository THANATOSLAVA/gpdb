package end2end

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"os"
	"os/exec"
	"path"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/confluentinc/confluent-kafka-go/kafka"
	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/greenplum-db/gp-common-go-libs/testhelper"
	"github.com/greenplum-db/gpss/kafkaload"
	"github.com/greenplum-db/gpss/utils/db"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/onsi/gomega/gexec"
)

var kafkaloaderPath = "../../gpkafkaload.test"
var testSeq = 0

func isPanicOutput(output []byte) bool {
	ok, _ := regexp.Match("(?m)^panic: ", output)
	return ok
}

func getExitCode(output []byte) int {
	reg, _ := regexp.Compile("kafkaload.ErrCode: [0-9]")
	str := reg.FindString(string(output))

	var code int
	fmt.Sscanf(str, "kafkaload.ErrCode: %d", &code)
	return code
}

func kafkaLoaderEndEOF(config string) (string, error) {
	gplog.Debug(fmt.Sprintf(">>>>>%s<<<<<", CurrentGinkgoTestDescription().TestText))
	covFile := getCoveragePath(fmt.Sprintf("kafka_cov_e2e_%d", testSeq))
	testSeq++
	command := exec.Command(kafkaloaderPath, "--kafka-args", "load", "--kafka-args", "--quit-at-eof", "--kafka-args", config, "-test.coverprofile", covFile)
	var err error
	output, err := command.CombinedOutput()
	gplog.Debug(string(output))
	if isPanicOutput(output) {
		Fail("gpkafkaload panic")
	}
	if err != nil {
		gplog.Debug("gpkafkaload starts failed %v", err)
	}
	exitCode := getExitCode(output)
	if exitCode != 0 {
		err = fmt.Errorf("")
	}

	return string(output), err
}

func kafkaLoader(config string) (*os.Process, *os.ProcessState, *bytes.Buffer) {
	gplog.Debug(fmt.Sprintf(">>>>>%s<<<<<", CurrentGinkgoTestDescription().TestText))
	covFile := getCoveragePath(fmt.Sprintf("kafka_cov_e2e_%d", testSeq))
	testSeq++
	command := exec.Command(kafkaloaderPath, "--kafka-args", "load", "--kafka-args", config, "-test.coverprofile", covFile)
	buf := &bytes.Buffer{}
	command.Stdout = buf
	err := command.Start()
	if err != nil {
		gplog.Debug(fmt.Sprintf("gpkafkaload failed:%s", err))
		Fail("gpkafkaload failed")
	}

	// wait for gpkafka to create pid file
	pidFile := fmt.Sprintf("/tmp/gpkafka.%d", command.Process.Pid)
	for {
		_, err = os.Stat(pidFile)
		if err == nil {
			break
		} else {
			if os.IsNotExist(err) {
				time.Sleep(time.Second)
			} else {
				gplog.Debug(fmt.Sprintf("gpkafkaload failed:%s", err))
				Fail("gpkafkaload failed")
			}
		}
	}

	return command.Process, command.ProcessState, buf
}

func writeToTopic(messages []string, brokers string, topic string, partition int32, offset kafka.Offset) {
	p, err := kafka.NewProducer(&kafka.ConfigMap{"bootstrap.servers": brokers})
	if err != nil {
		Fail(fmt.Sprintf("Failed to new producer: %v\n", err))
	}
	defer p.Close()

	topicPartition := &kafka.TopicPartition{
		Topic:     &topic,
		Partition: partition,
		Offset:    offset,
	}
	for i := 0; i < len(messages); i++ {
		err = p.Produce(&kafka.Message{
			TopicPartition: *topicPartition,
			Value:          []byte(messages[i]),
			Headers:        nil},
			nil)
		if err != nil {
			Fail(fmt.Sprintf("Failed to produce message to kafka %v\n", err))
		}

		e := <-p.Events()
		var m *kafka.Message
		switch event := e.(type) {
		case *kafka.Message:
			m = e.(*kafka.Message)
		case kafka.Error:
			Fail(fmt.Sprintf("%% Error: %v\n", event))
		default:
			Fail(fmt.Sprintf("%% Unhandled event %T ignored: %v\n", event, event))
		}
		if m.TopicPartition.Error != nil {
			Fail(fmt.Sprintf("Delivery failed: %v\n", m.TopicPartition.Error))
		} else {
			gplog.Debug("Delivered message to topic %s [%d] at offset %v\n",
				*m.TopicPartition.Topic, m.TopicPartition.Partition, m.TopicPartition.Offset)
		}
	}

	p.Flush(2 * 1000)
}

func createTopic(topic string, cntPartitions int) {
	_, err := exec.LookPath("kafka-topics.sh")
	if err != nil {
		Fail(fmt.Sprintf("Cannot find 'kafka-topics.sh': %v", err))
	}

	command := exec.Command("kafka-topics.sh", "--delete", "--zookeeper", "localhost:2181", "--topic", topic)
	command.Wait()
	output, err := command.CombinedOutput()
	if err != nil {
		gplog.Debug(fmt.Sprintf("Cannot delete topic '%s': %v\n", topic, string(output)))
	}

	command = exec.Command("kafka-topics.sh", "--create", "--zookeeper", "localhost:2181",
		"--replication-factor", "1", "--partitions", strconv.Itoa(cntPartitions), "--topic", topic)
	command.Wait()
	output, err = command.CombinedOutput()
	if err != nil {
		Fail(fmt.Sprintf("Cannot create topic '%s': %v", topic, string(output)))
	}
}

func kafkaWriteMessages(message []string, config *kafkaload.Config) {
	createTopic(config.Kafka.Input.Source.Topic, 1)
	writeToTopic(message, config.Kafka.Input.Source.Brokers, config.Kafka.Input.Source.Topic, 0, kafka.OffsetBeginning)
}

func getConfigPath(configFile string) string {
	return path.Join("../config", configFile)
}

func getCoveragePath(configFile string) string {
	covPath := "../coverage"
	return path.Join(covPath, configFile)
}

func convertToCsvString(columns []string) string {
	buffer := bytes.Buffer{}
	w := csv.NewWriter(&buffer)
	w.Write(columns)
	w.Flush()
	return buffer.String()
}
func TestEndToEnd(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "EndToEnd Suite")
}

var _ = Describe("kafkloader end to end integration tests", func() {
	var testdbConn db.GPDBConnection
	BeforeSuite(func() {
		var err error
		gplog.InitializeLogging("gpkafkaload_end2end", "./")
		exec.Command("dropdb", "-h", "localhost", "-U", "gpadmin", "testdb").Run()
		err = exec.Command("createdb", "-h", "localhost", "-U", "gpadmin", "testdb").Run()
		if err != nil {
			Fail(fmt.Sprintf("Could not create testdb: %v", err))
		}

		configFile := getConfigPath("simple_correct.yml")
		config := kafkaload.ParseConfig(configFile)
		testdbConn, err = db.OpenDBConn("testdb", config.User, config.Host, config.Port)
		if err != nil {
			Fail(fmt.Sprintf("Could not connect to database testdb: %v", err))
		}
	})
	AfterSuite(func() {
		if testdbConn != nil {
			testdbConn.Close()
		}

		gexec.CleanupBuildArtifacts()
		err := exec.Command("dropdb", "-h", "localhost", "-U", "gpadmin", "testdb").Run()
		if err != nil {
			Fail(fmt.Sprintf("Could not drop testdb: %v\n", err))
		}
	})

	Describe("kafka loader end_to_end runs successfully", func() {
		BeforeEach(func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP TABLE IF EXISTS tbl_1_column_text;")
		})

		It("load a string from kafka into database", func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 TEXT);")
			message := "test string1"

			configFile := getConfigPath("simple_correct.yml")
			config := kafkaload.ParseConfig(configFile)
			kafkaWriteMessages([]string{message}, config)

			kafkaLoaderEndEOF(configFile)
			result := make([]int, 0)
			testdbConn.Connection().Select(&result, fmt.Sprintf("SELECT count(*) from tbl_1_column_text where c1 like '%%%s%%';", message))
			Expect(result[0]).To(Equal(1))
		})

		It("load a csv message of various types from kafka into database", func() {
			c1 := "100000000000"
			c2 := "100000000000"
			c3 := "101010101010101"
			c4 := "01010101010"
			c5 := "true"
			c6 := `(3,4),(1,2)`
			c8 := "testchar10"
			c9 := "testvarchar20"
			c10 := `1:2:3:4:5:6:7:8/128`
			c11 := `<(1,2),3>`
			c12 := "2018-05-16"
			c13 := "5.03"
			c14 := "7.7"
			c15 := `ffff:1::/128`
			c16 := "100"
			c17 := `1 year 2 mons 3 days 04:05:06`
			c18 := `{"a":1, "b":"c"}`
			c19 := `[(1,2),(3,4)]`
			c20 := `12:34:56:78:9a:bc`
			c21 := `$92,233,720,368,547,758.07`
			c22 := `((1,2),(3,4),(5,6))`
			c23 := `(1,2)`
			c24 := `((1,2),(3,4),(5,6))`
			c25 := "3.22222"
			c26 := "1000000"
			c27 := "32767"
			c28 := "abcdefghijklmnopqrstuvwxyz"
			c29 := `04:05:06.789`
			c30 := `04:05:06+07`
			c31 := `2018-01-15 03:09:51.234567`
			c32 := `2018-05-16 03:03:26.141718-04`
			c33 := "a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a11"
			c34 := `<root></root>`
			message := convertToCsvString([]string{c1, c2, c3, c4, c5, c6, c8, c9, c10, c11, c12, c13, c14, c15, c16, c17, c18, c19, c20,
				c21, c22, c23, c24, c25, c26, c27, c28, c29, c30, c31, c32, c33, c34})

			// Create test table
			sql := `
			CREATE TABLE tbl_various_types(
				col1 BIGINT,
				col2 bigserial,
				col3 bit(15),
				col4 varbit(15),
				col5 bool,
				col6 box,
				col8 CHAR(10),
				col9 VARCHAR(20),
				col10 cidr,
				col11 circle,
				col12 DATE,
				col13 DECIMAL(8,2),
				col14 FLOAT,
				col15 inet,
				col16 INT,
				col17 INTERVAL(5),
				col18 json,
				col19 lseg,
				col20 macaddr,
				col21 money,
				col22 PATH,
				col23 point,
				col24 polygon,
				col25 REAL,
				col26 serial,
				col27 SMALLINT,
				col28 text,
				col29 TIME,
				col30 timetz,
				col31 TIMESTAMP,
				col32 timestamptz,
				col33 uuid,
				col34 xml);
			`
			testhelper.AssertQueryRuns(testdbConn.Connection(), sql)

			// Parse config file
			configFile := getConfigPath("end2end_test_various_types.yml")
			config := kafkaload.ParseConfig(configFile)

			// Write message to kafka
			kafkaWriteMessages([]string{message}, config)

			// Run gpkafkaload
			kafkaLoaderEndEOF(configFile)

			// Check result
			type ResultType struct {
				Col1  string
				Col2  string
				Col3  string
				Col4  string
				Col5  string
				Col6  string
				Col8  string
				Col9  string
				Col10 string
				Col11 string
				Col12 string
				Col13 string
				Col14 string
				Col15 string
				Col16 string
				Col17 string
				Col18 string
				Col19 string
				Col20 string
				Col21 string
				Col22 string
				Col23 string
				Col24 string
				Col25 string
				Col26 string
				Col27 string
				Col28 string
				Col29 string
				Col30 string
				Col31 string
				Col32 string
				Col33 string
				Col34 string
			}
			result := make([]ResultType, 0)

			sql = `SET TIME ZONE '-04';SELECT
			Col1::TEXT,
			Col2::TEXT,
			Col3::TEXT,
			Col4::TEXT,
			Col5::TEXT,
			Col6::TEXT,
			Col8::TEXT,
			Col9::TEXT,
			Col10::TEXT,
			Col11::TEXT,
			Col12::TEXT,
			Col13::TEXT,
			Col14::TEXT,
			Col15::TEXT,
			Col16::TEXT,
			Col17::TEXT,
			Col18::TEXT,
			Col19::TEXT,
			Col20::TEXT,
			Col21::TEXT,
			Col22::TEXT,
			Col23::TEXT,
			Col24::TEXT,
			Col25::TEXT,
			Col26::TEXT,
			Col27::TEXT,
			Col28::TEXT,
			Col29::TEXT,
			Col30::TEXT,
			Col31::TEXT,
			Col32::TEXT,
			Col33::TEXT,
			Col34::TEXT
			FROM tbl_various_types`
			if err := testdbConn.Connection().Select(&result, sql); err != nil {
				Fail(fmt.Sprintf("Failed to execute SQL: %s. %v", sql, err))
			}

			Expect(len(result)).To(Equal(1))
			r := result[0]
			Expect(r.Col1).To(Equal(c1))
			Expect(r.Col2).To(Equal(c2))
			Expect(r.Col3).To(Equal(c3))
			Expect(r.Col4).To(Equal(c4))
			Expect(r.Col5).To(Equal(c5))
			Expect(r.Col6).To(Equal(c6))
			Expect(r.Col8).To(Equal(c8))
			Expect(r.Col9).To(Equal(c9))
			Expect(r.Col10).To(Equal(c10))
			Expect(r.Col11).To(Equal(c11))
			Expect(r.Col12).To(Equal(c12))
			Expect(r.Col13).To(Equal(c13))
			Expect(r.Col14).To(Equal(c14))
			Expect(r.Col15).To(Equal(c15))
			Expect(r.Col16).To(Equal(c16))
			Expect(r.Col17).To(Equal(c17))
			Expect(r.Col18).To(Equal(c18))
			Expect(r.Col19).To(Equal(c19))
			Expect(r.Col20).To(Equal(c20))
			Expect(r.Col21).To(Equal(c21))
			Expect(r.Col22).To(Equal(c22))
			Expect(r.Col23).To(Equal(c23))
			Expect(r.Col24).To(Equal(c24))
			Expect(r.Col25).To(Equal(c25))
			Expect(r.Col26).To(Equal(c26))
			Expect(r.Col27).To(Equal(c27))
			Expect(r.Col28).To(Equal(c28))
			Expect(r.Col29).To(Equal(c29))
			Expect(r.Col30).To(Equal(c30))
			Expect(r.Col31).To(Equal(c31))
			Expect(r.Col32).To(Equal(c32))
			Expect(r.Col33).To(Equal(c33))
			Expect(r.Col34).To(Equal(c34))
		})
	})

	Describe("kafka loader end_to_end exports kafka connection error", func() {
		BeforeEach(func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP TABLE IF EXISTS tbl_1_column_text;")
		})

		It("gpkafkaload should run successfully if there is an invalid broker and a correct broker", func() {
			message := "test string2"
			testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 TEXT);")

			configFile := getConfigPath("end2end_test_contains_invalid_brokers.yml")
			config := kafkaload.ParseConfig(configFile)
			kafkaWriteMessages([]string{message}, config)

			output, err := kafkaLoaderEndEOF(configFile)
			Expect(err).Should(BeNil())
			Expect(strings.Contains(output, "Connection refused")).To(BeTrue())

			result := make([]int, 0)
			testdbConn.Connection().Select(&result, fmt.Sprintf("SELECT count(*) from tbl_1_column_text where c1 like '%%%s%%';", message))
			Expect(result[0]).To(Equal(1))
		})
		It(`librdkafka should get "connection refused" if the only broker is invalid`, func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 TEXT);")
			configFile := getConfigPath("end2end_test_kafka_connection_refused.yml")
			output, err := kafkaLoaderEndEOF(configFile)
			Expect(err).ShouldNot(BeNil())
			Expect(strings.Contains(output, "Connection refused")).To(BeTrue())
		})
	})

	Describe("kafka loader end_to_end exports gpdb connection error", func() {
		BeforeEach(func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP TABLE IF EXISTS tbl_1_column_text;")
		})

		It("failed to connect to gpdb, invalid port", func() {
			message := "test string3"
			configFile := getConfigPath("end2end_test_gpdb_connection_refused.yml")
			config := kafkaload.ParseConfig(configFile)
			kafkaWriteMessages([]string{message}, config)
			output, err := kafkaLoaderEndEOF(configFile)
			Expect(err).ShouldNot(BeNil())
			Expect(strings.Contains(output, "Connection refused")).To(BeTrue())
			Expect(strings.Contains(output, `Is the server running on host "localhost" and accepting`)).To(BeTrue())
			Expect(strings.Contains(output, `TCP/IP connections on port 5555?`)).To(BeTrue())
		})

		It("non exist db", func() {
			message := "test string4"
			configFile := getConfigPath("end2end_test_invalid_db.yml")
			config := kafkaload.ParseConfig(configFile)
			kafkaWriteMessages([]string{message}, config)
			output, err := kafkaLoaderEndEOF(configFile)
			Expect(err).ShouldNot(BeNil())
			Expect(strings.Contains(output, `Database "invalid_db" does not exist, exiting`)).To(BeTrue())
		})

		It("non exist schema", func() {
			message := "test string5"
			configFile := getConfigPath("end2end_test_invalid_schema.yml")
			config := kafkaload.ParseConfig(configFile)
			kafkaWriteMessages([]string{message}, config)
			output, err := kafkaLoaderEndEOF(configFile)
			Expect(err).ShouldNot(BeNil())
			Expect(strings.Contains(output, `schema "non_exist_schema" does not exist`)).To(BeTrue())
		})

		It("non exist table", func() {
			message := "test string6"
			configFile := getConfigPath("end2end_test_invalid_table.yml")
			config := kafkaload.ParseConfig(configFile)
			kafkaWriteMessages([]string{message}, config)
			output, err := kafkaLoaderEndEOF(configFile)
			Expect(err).ShouldNot(BeNil())
			Expect(strings.Contains(output, `relation "public.non_exist_table" does not exist`)).To(BeTrue())
		})
		It("non exist user name", func() {
			message := "test string7"
			configFile := getConfigPath("end2end_test_invalid_username.yml")
			config := kafkaload.ParseConfig(configFile)
			kafkaWriteMessages([]string{message}, config)
			output, err := kafkaLoaderEndEOF(configFile)
			Expect(err).ShouldNot(BeNil())
			Expect(strings.Contains(output, `no pg_hba.conf entry for host "127.0.0.1", user "invalid"`)).To(BeTrue())
		})
	})

	Describe("kafka loader end_to_end data format error", func() {
		BeforeEach(func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP TABLE IF EXISTS tbl_int_int;")
		})

		It("kafka message with newline will be split into multiple rows", func() {
			message := "1, 100\n"

			errorMesage := "missing data for column"
			testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_int_int(c1 INT, c2 INT);")

			configFile := getConfigPath("end2end_test_invalid_data_no_errorlimit.yml")
			config := kafkaload.ParseConfig(configFile)
			kafkaWriteMessages([]string{message}, config)

			output, err := kafkaLoaderEndEOF(configFile)
			Expect(err).ShouldNot(BeNil())
			Expect(strings.Contains(output, errorMesage)).To(BeTrue())

			message = "1, 100\n1,100"
			kafkaWriteMessages([]string{message}, config)
			output, err = kafkaLoaderEndEOF(configFile)
			Expect(err).Should(BeNil())

			result := make([]int, 0)
			err = testdbConn.Connection().Select(&result, fmt.Sprintf("SELECT count(*) from tbl_int_int where c1=1;"))
			Expect(err).Should(BeNil())
			Expect(result[0]).To(Equal(2))
		})

		It("gpkafkaload should error out if column number in data doesn't match target table", func() {
			message := "1, 2, 3"
			errorMesage := "extra data after last expected column"
			testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_int_int(c1 INT, c2 INT);")

			configFile := getConfigPath("end2end_test_invalid_data_no_errorlimit.yml")
			config := kafkaload.ParseConfig(configFile)
			kafkaWriteMessages([]string{message}, config)

			output, err := kafkaLoaderEndEOF(configFile)
			Expect(err).ShouldNot(BeNil())
			Expect(strings.Contains(output, errorMesage)).To(BeTrue())
		})

		It("gpkafkaload should error out if there's invalid data and the error limit is 0", func() {
			message := "1, 'AAA'"
			errorMesage := "invalid input syntax for integer"
			testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_int_int(c1 INT, c2 INT);")

			configFile := getConfigPath("end2end_test_invalid_data_no_errorlimit.yml")
			config := kafkaload.ParseConfig(configFile)
			kafkaWriteMessages([]string{message}, config)

			output, err := kafkaLoaderEndEOF(configFile)
			Expect(err).ShouldNot(BeNil())
			Expect(strings.Contains(output, errorMesage)).To(BeTrue())
		})

		It("gpkafkaload should proceed when the number of invalid data is less than error_limit", func() {
			numValidLines := 10
			numInvalidLines := 2
			testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_int_int(c1 INT, c2 INT);")

			configFile := getConfigPath("end2end_test_invalid_data_errorlimit_3.yml")
			config := kafkaload.ParseConfig(configFile)

			messages := make([]string, 0)
			for i := 0; i < numValidLines; i++ {
				messages = append(messages, fmt.Sprintf("1, %d", i))
			}
			for i := 0; i < numInvalidLines; i++ {
				messages = append(messages, fmt.Sprintf("1, '%d'", i))
			}

			kafkaWriteMessages(messages, config)

			output, err := kafkaLoaderEndEOF(configFile)
			Expect(err).Should(BeNil())

			result := make([]int, 0)
			err = testdbConn.Connection().Select(&result, fmt.Sprintf("SELECT count(*) from tbl_int_int where c1=1;"))
			Expect(err).Should(BeNil())
			Expect(result[0]).To(Equal(numValidLines))
			Expect(strings.Contains(output, fmt.Sprintf("Inserted %v rows", numValidLines))).To(BeTrue())
			Expect(strings.Contains(output, fmt.Sprintf("Rejected %v rows", numInvalidLines))).To(BeTrue())
		})

		It("gpkafkaload should error out when the number of invalid data reaches error_limit", func() {
			numValidLines := 10
			numInvalidLines := 3
			testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_int_int(c1 INT, c2 INT);")

			configFile := getConfigPath("end2end_test_invalid_data_errorlimit_3.yml")
			config := kafkaload.ParseConfig(configFile)

			messages := make([]string, 0)
			for i := 0; i < numValidLines; i++ {
				messages = append(messages, fmt.Sprintf("1, %d", i))
			}
			for i := 0; i < numInvalidLines; i++ {
				messages = append(messages, fmt.Sprintf("1, '%d'", i))
			}

			kafkaWriteMessages(messages, config)

			result, err := kafkaLoaderEndEOF(configFile)
			Expect(err).ShouldNot(BeNil())
			Expect(strings.Contains(result, "Segment reject limit reached")).To(BeTrue())
		})

		It("gpkafkaload should proceed when the number of invalid data is less than error_limit in percentage", func() {
			// default gp_reject_percent_threshold is 300. 33/(300+33) < 10%
			numValidLines := 300
			numInvalidString := 33
			testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_int_int(c1 INT, c2 INT);")

			configFile := getConfigPath("end2end_test_invalid_data_errorlimit_10_percent.yml")
			config := kafkaload.ParseConfig(configFile)

			messages := make([]string, 0)
			for i := 0; i < numValidLines; i++ {
				messages = append(messages, fmt.Sprintf("1, %d", i))
			}
			for i := 0; i < numInvalidString; i++ {
				messages = append(messages, fmt.Sprintf("1, '%d'", i))
			}

			kafkaWriteMessages(messages, config)

			_, err := kafkaLoaderEndEOF(configFile)
			Expect(err).Should(BeNil())

			result := make([]int, 0)
			err = testdbConn.Connection().Select(&result, fmt.Sprintf("SELECT count(*) from tbl_int_int where c1=1;"))
			Expect(err).Should(BeNil())
			Expect(result[0]).To(Equal(numValidLines))
		})

		It("gpkafkaload should error out when the number of invalid data reaches error_limit in percentage", func() {
			// default gp_reject_percent_threshold is 300. 34/(300+34) > 10%
			numValidLines := 300
			numInvalidString := 34

			testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_int_int(c1 INT, c2 INT);")

			configFile := getConfigPath("end2end_test_invalid_data_errorlimit_10_percent.yml")
			config := kafkaload.ParseConfig(configFile)

			messages := make([]string, 0)
			for i := 0; i < numValidLines; i++ {
				messages = append(messages, fmt.Sprintf("1, %d", i))
			}
			for i := 0; i < numInvalidString; i++ {
				messages = append(messages, fmt.Sprintf("1, '%d'", i))
			}

			kafkaWriteMessages(messages, config)

			output, err := kafkaLoaderEndEOF(configFile)
			Expect(err).ShouldNot(BeNil())
			Expect(strings.Contains(output, "Segment reject limit reached")).To(BeTrue())
		})
	})

	Describe("gpkafkaload runs multiple batches", func() {
		BeforeEach(func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP TABLE IF EXISTS tbl_1_column_text;")
		})

		It("gpkafkaload can load multiple lines of data from kafka to GPDB", func() {
			numLines := 2500
			testString := "test string"

			testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 TEXT);")

			configFile := getConfigPath("simple_correct.yml")
			config := kafkaload.ParseConfig(configFile)

			messages := make([]string, numLines)
			for i := 0; i < numLines; i++ {
				messages[i] = fmt.Sprintf("%s: %d", testString, i)
			}
			kafkaWriteMessages(messages, config)

			_, err := kafkaLoaderEndEOF(configFile)
			Expect(err).Should(BeNil())

			result := make([]int, 0)
			testdbConn.Connection().Select(&result, fmt.Sprintf("SELECT count(*) from tbl_1_column_text where c1 like '%%%s%%';", testString))
			Expect(result[0]).To(Equal(numLines))
		})
	})

	Describe("kafka loader end_to_end load data from multiple partitions", func() {
		BeforeEach(func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP TABLE IF EXISTS tbl_1_column_text;")
		})

		It("create a topic of 3 partitions, write data to all 3 partitions, gpkafkaload can read all data", func() {
			numPartitions := 3
			//lines per partition
			numLines := 100
			testString := "test string"

			testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 TEXT);")

			configFile := getConfigPath("end2end_test_multi_partitions.yml")
			config := kafkaload.ParseConfig(configFile)

			createTopic(config.Kafka.Input.Source.Topic, numPartitions)
			for i := 0; i < numPartitions; i++ {
				messages := make([]string, numLines)
				for j := 0; j < numLines; j++ {
					messages[j] = fmt.Sprintf("%s_part:%d_line:%d", testString, i, j)
				}
				writeToTopic(messages, config.Kafka.Input.Source.Brokers, config.Kafka.Input.Source.Topic, int32(i), kafka.OffsetBeginning)
			}
			output, err := kafkaLoaderEndEOF(configFile)
			Expect(err).Should(BeNil())

			result := make([]int, 0)
			testdbConn.Connection().Select(&result, fmt.Sprintf("SELECT count(*) from tbl_1_column_text where c1 like '%%%s%%';", testString))
			Expect(result[0]).To(Equal(numLines * numPartitions))

			Expect(strings.Contains(output, fmt.Sprintf("Inserted %v rows", numLines*numPartitions))).To(BeTrue())
			for i := 0; i < numPartitions; i++ {
				Expect(strings.Contains(output, fmt.Sprintf("Partition %v at offset %v", i, numLines-1))).To(BeTrue())
			}
		})

		It("create a topic of 3 partitions, write data to 2 out of the 3 partitions, gpkafkaload can read all data", func() {
			numPartitions := 3
			writePartitions := 2
			//lines per partition
			numLines := 900
			testString := "test string"

			testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 TEXT);")

			configFile := getConfigPath("end2end_test_multi_partitions.yml")
			config := kafkaload.ParseConfig(configFile)

			createTopic(config.Kafka.Input.Source.Topic, numPartitions)
			for i := 0; i < writePartitions; i++ {
				messages := make([]string, numLines)
				for j := 0; j < numLines; j++ {
					messages[j] = fmt.Sprintf("%s_part:%d_line:%d\n", testString, i, j)
				}
				writeToTopic(messages, config.Kafka.Input.Source.Brokers, config.Kafka.Input.Source.Topic, int32(i), kafka.OffsetBeginning)
			}
			_, err := kafkaLoaderEndEOF(configFile)
			Expect(err).Should(BeNil())

			result := make([]int, 0)
			testdbConn.Connection().Select(&result, fmt.Sprintf("SELECT count(*) from tbl_1_column_text where c1 like '%%%s%%';", testString))
			Expect(result[0]).To(Equal(numLines * writePartitions))
		})
	})

	Describe("kafka loader continues to consumer data after EOF ", func() {
		const kafkaProduceTimeOut time.Duration = 2 * time.Second
		//TODO need a const to record the consumer.Poll timeout.
		const kafkaConsumeTimeOut time.Duration = 1 * time.Second

		BeforeEach(func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP TABLE IF EXISTS tbl_1_column_text;")
		})

		It("kafka loader consumers new messages after EOF and reading timeout", func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 TEXT);")

			configFile := getConfigPath("simple_correct.yml")
			config := kafkaload.ParseConfig(configFile)
			createTopic(config.Kafka.Input.Source.Topic, 1)
			process, _, buf := kafkaLoader(configFile)
			time.Sleep(kafkaConsumeTimeOut)
			message := "test string"
			writeToTopic([]string{message}, config.Kafka.Input.Source.Brokers, config.Kafka.Input.Source.Topic, 0, kafka.OffsetBeginning)
			time.Sleep(kafkaProduceTimeOut)
			result := make([]int, 0)
			testdbConn.Connection().Select(&result, fmt.Sprintf("SELECT count(*) from tbl_1_column_text where c1 like '%%%s%%';", message))
			gplog.Debug(buf.String())
			process.Kill()
			Expect(result[0]).To(Equal(1))
		})
		It("kafka loader doesn't stop after reading one partition EOF", func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 TEXT);")

			configFile := getConfigPath("simple_correct.yml")
			config := kafkaload.ParseConfig(configFile)

			createTopic(config.Kafka.Input.Source.Topic, 2)
			message := "test string"
			//write to partition 0
			writeToTopic([]string{message}, config.Kafka.Input.Source.Brokers, config.Kafka.Input.Source.Topic, 0, kafka.OffsetBeginning)
			process, _, buf := kafkaLoader(configFile)
			time.Sleep(kafkaConsumeTimeOut)
			//wirte to partition 1
			writeToTopic([]string{message}, config.Kafka.Input.Source.Brokers, config.Kafka.Input.Source.Topic, 1, kafka.OffsetBeginning)
			time.Sleep(kafkaProduceTimeOut)
			result := make([]int, 0)
			testdbConn.Connection().Select(&result, fmt.Sprintf("SELECT count(*) from tbl_1_column_text where c1 like '%%%s%%';", message))
			gplog.Debug(buf.String())
			process.Kill()
			Expect(result[0]).To(Equal(2))
		})
	})

	Describe("kafka loader stops after receiving Ctrl+C", func() {
		BeforeEach(func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP TABLE IF EXISTS tbl_1_column_text;")
		})

		It("kafka loader exits after receiving Ctrl+C", func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 TEXT);")

			configFile := getConfigPath("simple_correct.yml")
			config := kafkaload.ParseConfig(configFile)

			partitions := 2
			createTopic(config.Kafka.Input.Source.Topic, partitions)
			message := "test string"
			//write message to each partition
			for i := 0; i < partitions; i++ {
				writeToTopic([]string{message}, config.Kafka.Input.Source.Brokers, config.Kafka.Input.Source.Topic, int32(i), kafka.OffsetBeginning)
			}
			process, _, buf := kafkaLoader(configFile)
			//send SIGINT
			process.Signal(syscall.SIGINT)

			c := make(chan int)
			var state *os.ProcessState

			go func() {
				state, _ = process.Wait()
				c <- 0
			}()
			select {
			case <-c:
				output := buf.String()
				gplog.Debug(output)
				Expect(state).ToNot(BeNil())
				Expect(state.Exited()).To(BeTrue())
				Expect(state.Success()).To(BeTrue())
				Expect(strings.Contains(output, fmt.Sprintf("Inserted %v rows", partitions)))
				Expect(strings.Contains(output, "Rejected 0 rows"))
				Expect(strings.Contains(output, "Operation is interrupted by user, exit"))
			case <-time.After(time.Second * 3):
				Fail("timeout")
			}
		})
	})

	Describe("gpkafkaload loads data in batches, a batch of data is committed to database in one single transaction", func() {
		BeforeEach(func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP TABLE IF EXISTS tbl_int_int;")
		})

		It("gpkafkaload commits a batch when the row size reaches 'max_row' in config", func() {
			numLines := 4000

			testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_int_int(c1 int, c2 int);")

			configFile := getConfigPath("end2end_test_max_row_1000_interval_0.yml")
			config := kafkaload.ParseConfig(configFile)

			messages := make([]string, numLines)
			for i := 0; i < numLines; i++ {
				// Use same value for the distribution key to make all data on the same segment.
				messages[i] = fmt.Sprintf("1, %d", i)
			}
			kafkaWriteMessages(messages, config)

			_, err := kafkaLoaderEndEOF(configFile)
			Expect(err).Should(BeNil())

			result := make([]int, 0)
			testdbConn.Connection().Select(&result, "SELECT count(*) from tbl_int_int where c1 = 1")
			Expect(result[0]).To(Equal(numLines))

			// xmin is a hidden column represent the transation id of the insert query.
			// Data of each batch has different transation id.
			// Since all data will be on the same segment, number of distinct transation id is equal to number batches.
			sql := `select count(distinct(xmin::text)) from tbl_int_int group by gp_segment_id;`
			batchSize, _ := strconv.Atoi(config.Kafka.Commit.MaxRow)
			batchCount := (numLines-1)/batchSize + 1
			result = make([]int, 0)
			testdbConn.Connection().Select(&result, sql)
			Expect(result[0]).To(Equal(batchCount))
		})

		It("gpkafkaload commits a batch when the reading time reaches 'interval' in config", func() {
			numLines := 5000
			interval := 100
			diff := 10

			testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_int_int(c1 int, c2 int);")

			configFile := getConfigPath("end2end_test_max_row_0_interval_100ms.yml")
			config := kafkaload.ParseConfig(configFile)

			messages := make([]string, numLines)
			for i := 0; i < numLines; i++ {
				// Use same value for the distribution key to make all data on the same segment.
				messages[i] = fmt.Sprintf("1, %d", i)
			}
			kafkaWriteMessages(messages, config)

			output, err := kafkaLoaderEndEOF(configFile)
			Expect(err).Should(BeNil())

			outputLines := strings.Split(output, "\n")
			batchCnt := 0
			reg, _ := regexp.Compile("Batch flow read [0-9]+ rows in [0-9]+ ms")
			for _, out := range outputLines {
				str := reg.FindString(out)
				batchTime := 0
				batchRow := 0
				if str == "" {
					continue
				}

				fmt.Sscanf(str, "Batch flow read %d rows in %d ms", &batchRow, &batchTime)
				Expect(batchTime < interval+diff).To(BeTrue())
				if batchRow > 0 {
					batchCnt++
				}
			}

			result := make([]int, 0)
			testdbConn.Connection().Select(&result, "SELECT count(*) from tbl_int_int where c1 = 1")
			Expect(result[0]).To(Equal(numLines))

			// xmin is a hidden column represent the transation id of the insert query.
			// Data of each batch has different transation id.
			// Since all data will be on the same segment, number of distinct transation id is equal to number batches.
			sql := `select count(distinct(xmin::text)) from tbl_int_int group by gp_segment_id;`
			result = make([]int, 0)
			testdbConn.Connection().Select(&result, sql)
			Expect(result[0]).To(Equal(batchCnt))
		})
	})

	Describe("kafka loader end_to_end verify history table", func() {
		BeforeEach(func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP TABLE IF EXISTS tbl_1_column_text;")
			testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP TABLE IF EXISTS gpkafka_tbl_1_column_text_b1dbe41a07afee9cdafd47018f70b783;")
		})

		It("create a topic of 3 partitions, write data to all 3 partitions, history table records correct offsets", func() {
			numPartitions := 3
			//lines per partition
			numLines := 1001
			testString := "test string"

			testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 TEXT);")

			configFile := getConfigPath("end2end_test_multi_partitions.yml")
			config := kafkaload.ParseConfig(configFile)

			createTopic(config.Kafka.Input.Source.Topic, numPartitions)
			for i := 0; i < numPartitions; i++ {
				messages := make([]string, numLines)
				for j := 0; j < numLines; j++ {
					messages[j] = fmt.Sprintf("%s_part:%d_line:%d", testString, i, j)
				}
				writeToTopic(messages, config.Kafka.Input.Source.Brokers, config.Kafka.Input.Source.Topic, int32(i), kafka.OffsetBeginning)
			}
			_, err := kafkaLoaderEndEOF(configFile)
			Expect(err).Should(BeNil())

			var sql string
			result := make([]int, 0)
			historyTable := "gpkafka_tbl_1_column_text_b1dbe41a07afee9cdafd47018f70b783"
			for i := 0; i < numPartitions; i++ {
				sql = fmt.Sprintf("select endoffset from %s where partitionid = %d order by endoffset desc", historyTable, i)
				testdbConn.Connection().Select(&result, sql)
				Expect(result[0]).To(Equal(numLines))
				result = make([]int, 0)
			}
		})

		It("create a topic of 3 partitions, write data to 2 out of the 3 partitions, history table can record correct offsets", func() {
			numPartitions := 3
			writePartitions := 2
			//lines per partition
			numLines := 1001
			testString := "test string"

			testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 TEXT);")

			configFile := getConfigPath("end2end_test_multi_partitions.yml")
			config := kafkaload.ParseConfig(configFile)

			createTopic(config.Kafka.Input.Source.Topic, numPartitions)
			for i := 0; i < writePartitions; i++ {
				messages := make([]string, numLines)
				for j := 0; j < numLines; j++ {
					messages[j] = fmt.Sprintf("%s_part:%d_line:%d\n", testString, i, j)
				}
				writeToTopic(messages, config.Kafka.Input.Source.Brokers, config.Kafka.Input.Source.Topic, int32(i), kafka.OffsetBeginning)
			}
			_, err := kafkaLoaderEndEOF(configFile)
			Expect(err).Should(BeNil())

			var sql string
			result := make([]int, 0)
			historyTable := "gpkafka_tbl_1_column_text_b1dbe41a07afee9cdafd47018f70b783"
			for i := 0; i < writePartitions; i++ {
				sql = fmt.Sprintf("select endoffset from %s where partitionid = %d order by endoffset desc", historyTable, i)
				testdbConn.Connection().Select(&result, sql)
				Expect(result[0]).To(Equal(numLines))
				result = make([]int, 0)
			}
			for i := writePartitions; i < numPartitions; i++ {
				sql = fmt.Sprintf("select endoffset from %s where partitionid = %d", historyTable, i)
				testdbConn.Connection().Select(&result, sql)
				Expect(result[0]).To(Equal(int(0)))
				result = make([]int, 0)
			}
		})
	})
})
