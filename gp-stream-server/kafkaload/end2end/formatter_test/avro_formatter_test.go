package end2end

import (
	"encoding/base64"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	gpss "github.com/pivotal/gp-stream-server"
	. "github.com/pivotal/gp-stream-server/kafkaload/end2end/test_utils"
	"github.com/pivotal/gp-stream-server/utils/testhelper"
)

func generateAvroData(records int, standaloneSchema bool) (data []byte, schemaPath string) {
	_, err := exec.LookPath("avro_datagen")
	if err != nil {
		Fail(fmt.Sprintf("Cannot find 'avro_datagen': %v", err))
	}

	filepath := fmt.Sprintf("/tmp/avro_%d", os.Getpid())
	avroType := "--container-normal"
	if standaloneSchema {
		avroType = "--standalone-schema"
	}
	cmd := exec.Command("avro_datagen", filepath, strconv.Itoa(records), avroType)
	o, err := cmd.CombinedOutput()
	if err != nil {
		Fail(fmt.Sprintf("avro_datagen failed: %v %s", err, string(o)))
	}

	data, err = os.ReadFile(filepath)
	if err != nil {
		Fail(fmt.Sprintf("read file failed: %v", err))
	}

	err = os.Remove(filepath)
	if err != nil {
		Fail(fmt.Sprintf("remove %s failed: %v", filepath, err))
	}

	if standaloneSchema {
		schemaPath = filepath + ".avsc"
	}
	return
}

var _ = Describe("gpkafka avro formatter end to end integration tests", func() {

	Describe("gpkafka avro formatter runs successfully", func() {
		BeforeEach(func() {
			testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS tbl_avro;")
		})

		It("load one avro message with schema included in message", func() {

			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_avro(c1 json);")

			records := 100
			data, _ := generateAvroData(records, false)
			data = data[8:] // skip 8 bytes header as it will be added by gpkafka
			configFile := GetConfigPath("end2end_test_avro_formatter.yml")
			config := ParseConfigForTest(configFile)

			source := &config.Source
			TruncateTopic(source.Brokers, source.Topic, []int32{0})
			WriteToTopic([]string{string(data)}, source.Brokers,
				source.Topic, 0, 0)

			output, _ := Loader.KafkaLoaderEndEOF(configFile)
			gpss.Glogger.Debug("kafka load output: %v", output)

			result := make([]struct {
				C1 string
			}, 0)
			err := TestdbConn.Select(&result, "SELECT * FROM tbl_avro")
			Expect(err).To(BeNil())
			Expect(result).To(HaveLen(records))
			Expect(result[0].C1).To(ContainSubstring(`"photo": "A"`))
		})

		It("load one avro message with schema included in message, bytes field converted to base64", func() {

			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_avro(c1 json);")

			records := 100
			data, _ := generateAvroData(records, false)
			data = data[8:] // skip 8 bytes header as it will be added by gpkafka
			configFile := GetConfigPath("end2end_test_avro_formatter_bytes_to_base64.yml")
			config := ParseConfigForTest(configFile)

			source := &config.Source
			TruncateTopic(source.Brokers, source.Topic, []int32{0})
			WriteToTopic([]string{string(data)}, source.Brokers,
				source.Topic, 0, 0)

			output, _ := Loader.KafkaLoaderEndEOF(configFile)
			gpss.Glogger.Debug("kafka load output: %v", output)

			result := make([]struct {
				C1 string
			}, 0)
			err := TestdbConn.Select(&result, "SELECT * FROM tbl_avro")
			Expect(err).To(BeNil())
			Expect(result).To(HaveLen(records))
			Expect(result[0].C1).To(ContainSubstring(`"photo": "QQBCAA=="`))
		})

		It("load one avro message with standalone schema file on the disk", func() {

			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_avro(c1 json);")

			records := 100
			data, schemaPath := generateAvroData(records, true)
			data = data[8:] // skip 8 bytes header as it will be added by gpkafka
			configFile := GetConfigPath("end2end_test_avro_formatter_ss.yml")
			config := ParseConfigForTestWithProperties(configFile, map[string]string{"schema_path": schemaPath})

			source := &config.Source
			TruncateTopic(source.Brokers, source.Topic, []int32{0})
			WriteToTopic([]string{string(data)}, source.Brokers,
				source.Topic, 0, 0)

			output, err := Loader.KafkaLoaderEndEOF(configFile, ConfigParams(fmt.Sprintf("schema_path=%s", schemaPath)))
			Expect(err).To(BeNil(), output)

			result := make([]struct {
				C1 string
			}, 0)
			err = TestdbConn.Select(&result, "SELECT * FROM tbl_avro")
			Expect(err).To(BeNil())
			Expect(result).To(HaveLen(records))
			Expect(result[0].C1).To(ContainSubstring(`"photo": "A"`))
		})

		It("load one avro message with standalone schema file on the disk, IGNORE_DESERIALIZE_ERROR=false", func() {
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_avro(c1 json);")

			records := 100
			data, _ := generateAvroData(records, true)
			data = data[8:] // skip 8 bytes header as it will be added by gpkafka
			configFile := GetConfigPath("end2end_test_avro_formatter_invalid_schema_path_ss.yml")
			config := ParseConfigForTestWithProperties(configFile, map[string]string{"ignore_error": "false"})

			source := &config.Source
			TruncateTopic(source.Brokers, source.Topic, []int32{0})
			WriteToTopic([]string{string(data)}, source.Brokers,
				source.Topic, 0, 0)

			defer func() {
				// To avoid disturbing other cases with offset error
				TableAndHistoryTableTeardown(config)
			}()
			output, err := Loader.KafkaLoaderEndEOF(configFile, ConfigParams("ignore_error=false"))
			Expect(err).To(HaveOccurred(), output)

			result := make([]struct {
				C1 string
			}, 0)
			err = TestdbConn.Select(&result, "SELECT * FROM tbl_avro")
			Expect(err).To(BeNil())
			Expect(result).To(HaveLen(0))
		})

		It("load one avro message with standalone schema file on the disk, IGNORE_DESERIALIZE_ERROR=true", func() {
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_avro(c1 json);")

			records := 100
			data, _ := generateAvroData(records, true)
			data = data[8:] // skip 8 bytes header as it will be added by gpkafka
			configFile := GetConfigPath("end2end_test_avro_formatter_invalid_schema_path_ss.yml")
			config := ParseConfigForTestWithProperties(configFile, map[string]string{"ignore_error": "true"})

			source := &config.Source
			TruncateTopic(source.Brokers, source.Topic, []int32{0})
			WriteToTopic([]string{string(data)}, source.Brokers,
				source.Topic, 0, 0)

			output, err := Loader.KafkaLoaderEndEOF(configFile, ConfigParams("ignore_error=true"))
			// Error limit is 10, so the error will be ignored.
			Expect(err).To(Succeed(), output)

			result := make([]struct {
				C1 string
			}, 0)
			err = TestdbConn.Select(&result, "SELECT * FROM tbl_avro")
			Expect(err).To(BeNil())
			Expect(result).To(HaveLen(0))
		})

		It("load one avro message with standalone schema, bytes field converted to base64", func() {

			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_avro(c1 json);")

			records := 100
			data, schemaPath := generateAvroData(records, true)
			data = data[8:] // skip 8 bytes header as it will be added by gpkafka
			configFile := GetConfigPath("end2end_test_avro_formatter_bytes_to_base64_ss.yml")
			config := ParseConfigForTestWithProperties(configFile, map[string]string{"schema_path": schemaPath})

			source := &config.Source
			TruncateTopic(source.Brokers, source.Topic, []int32{0})
			WriteToTopic([]string{string(data)}, source.Brokers,
				source.Topic, 0, 0)

			output, err := Loader.KafkaLoaderEndEOF(configFile, ConfigParams(fmt.Sprintf("schema_path=%s", schemaPath)))
			Expect(err).To(Succeed(), output)
			gpss.Glogger.Debug("kafka load output: %v", output)

			result := make([]struct {
				C1 string
			}, 0)
			err = TestdbConn.Select(&result, "SELECT * FROM tbl_avro")
			Expect(err).To(BeNil())
			Expect(result).To(HaveLen(records))
			Expect(result[0].C1).To(ContainSubstring(`"photo": "QQBCAA=="`))
		})

		// The sample message is provided by the customer
		It("load a sample avro message with standalone schema", func() {
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_avro(c1 json);")

			schemaPath := GetConfigPath("end2end_test_avro_formatter_ss_sample.avsc")
			schemaPath, err := filepath.Abs(schemaPath)
			Expect(err).To(Succeed())
			configFile := GetConfigPath("end2end_test_avro_formatter_ss.yml")
			Expect(err).To(Succeed())
			config := ParseConfigForTestWithProperties(configFile, map[string]string{"schema_path": schemaPath})

			data1, err := base64.StdEncoding.DecodeString("AFZjaGFuZWwtMmJlOWE1MDAtOGI3OS00ZTk2LThmZTYtMjZlOTAzMzFmZTkzJjAyLzE2LzIwMjEgMjM6MDk6MDhSZmxhZy00OTg0NDNmNC1mNDQzLTQ2YmYtODc2ZC0yOTViMTUwYzAxN2UBEnBhZ2UgMTcwMAx1cmwgMTfYT1hjb21tZW50LTU1YWIzYWZmLTFlYjctNGZmOC1iNDNlLWIyNjAxYjM5NWQzNiIBASIAGHRlc3QtdXNlci0xNzQzMzMzq5pAIRJuYW1lc3BhY2U=")
			Expect(err).To(Succeed())
			data2, err := base64.StdEncoding.DecodeString("AFZjaGFuZWwtOGQ5MmIxNDktYjI3Ni00MGQxLThmYTItYzg0MzZjZjAwNTg4JjAyLzE2LzIwMjEgMjM6MDk6MDRSZmxhZy0wYjAzZjk0Yy0xNjUyLTQ3MTEtYmY4ZC00ZmY3YTM5MjIzYzYBEnBhZ2UgMTMwMAx1cmwgMTP4PFhjb21tZW50LTQ0NDA4OWY5LWE4NTYtNGM2YS1iYTc3LTA3MzdiM2ExM2M2MRoBARoAGHRlc3QtdXNlci0xM83MzMzMZJRAGRJuYW1lc3BhY2U=")
			Expect(err).To(Succeed())

			source := &config.Source
			TruncateTopic(source.Brokers, source.Topic, []int32{0})
			WriteToTopic([]string{string(data1)}, source.Brokers,
				source.Topic, 0, 0)
			WriteToTopic([]string{string(data2)}, source.Brokers,
				source.Topic, 0, 0)

			output, err := Loader.KafkaLoaderEndEOF(configFile, ConfigParams(fmt.Sprintf("schema_path=%s", schemaPath)))
			Expect(err).To(Succeed(), output)

			result := make([]struct {
				C1 string
			}, 0)
			err = TestdbConn.Select(&result, "SELECT * FROM tbl_avro")
			Expect(err).To(BeNil())
			Expect(result).To(HaveLen(2))
		})

		It("load a sample avro message with standalone schema, message contains decimal fields", func() {
			createTableSQL := `create table employee(
    			empid varchar, 
    			lastname varchar,
    			firstname varchar,
    			commshonly int,
    			salary decimal,
    			salary0 decimal,
    			salary1 decimal,
    			rate decimal, 
    			hsalary decimal,
    			op varchar,
    			ts_ms timestamptz,
    			source_db varchar,
    			source_name varchar,
    			source_ts_ms timestamptz,
    			deleted varchar,
    			dbport varchar);`
			testhelper.AssertQueryRuns(TestdbConn, createTableSQL)
			defer testhelper.AssertQueryRuns(TestdbConn, "drop table if exists employee")

			caseName := "end2end_test_avro_formatter_with_decimal"
			schemaPath := GetConfigPath(fmt.Sprintf("%s.avsc", caseName))
			schemaPath, err := filepath.Abs(schemaPath)
			Expect(err).To(Succeed())
			configFile := GetConfigPath(fmt.Sprintf("%s.yml", caseName))
			Expect(err).To(Succeed())
			config := ParseConfigForTestWithProperties(configFile, map[string]string{"schema_path": schemaPath})

			source := &config.Source
			TruncateTopic(source.Brokers, source.Topic, []int32{0})

			dataFile := GetTestData(fmt.Sprintf("%s.avro", caseName))
			data, err := os.ReadFile(dataFile)
			Expect(err).To(Succeed())

			// produce data
			WriteBinaryToTopic([][]byte{data}, source.Brokers, source.Topic, 0, 0)

			output, err := Loader.KafkaLoaderEndEOF(configFile, ConfigParams(fmt.Sprintf("schema_path=%s", schemaPath)))
			Expect(err).To(Succeed(), output)

			result := make([]struct {
				EmpId     string
				LastName  string
				FirstName string
				Salary    string
				Salary0   string
				Salary1   string
				Rate      string
				HSalary   string
			}, 0)
			err = TestdbConn.Select(&result, "SELECT empid,lastname,firstname,salary,salary0,salary1,rate,HSalary FROM employee")
			Expect(err).To(BeNil())
			Expect(result).To(HaveLen(1))
			Expect(result[0].EmpId).To(Equal("emp"))
			Expect(result[0].FirstName).To(Equal("first"))
			Expect(result[0].LastName).To(Equal("last"))
			Expect(result[0].Salary).To(Equal("2800.00"))
			Expect(result[0].Rate).To(Equal("-12345678.00"))
			Expect(result[0].HSalary).To(Equal("987654321.0000000000"))
			Expect(result[0].Salary0).To(Equal("100.00"))
			Expect(result[0].Salary1).To(Equal("-201.00"))
		})

		It("load a sample avro message with standalone schema, message contains decimal fields with wrong decimal field", func() {
			// We need to ignore invalid logical types.
			createTableSQL := `create table employee(
				empid varchar,
				lastname varchar,
				firstname varchar,
				commshonly int,
				salary decimal,
				salary0 decimal,
				salary1 decimal,
				rate decimal,
				hsalary decimal,
				op varchar,
				ts_ms timestamptz,
				source_db varchar,
				source_name varchar,
				source_ts_ms timestamptz,
				deleted varchar,
				dbport varchar);`
			testhelper.AssertQueryRuns(TestdbConn, createTableSQL)
			defer testhelper.AssertQueryRuns(TestdbConn, "drop table if exists employee")

			caseName := "end2end_test_avro_formatter_with_wrong_decimal"
			schemaPath := GetConfigPath(fmt.Sprintf("%s.avsc", caseName))
			schemaPath, err := filepath.Abs(schemaPath)
			Expect(err).To(Succeed())
			configFile := GetConfigPath(fmt.Sprintf("%s.yml", caseName))
			Expect(err).To(Succeed())
			config := ParseConfigForTestWithProperties(configFile, map[string]string{"schema_path": schemaPath})

			source := &config.Source
			TruncateTopic(source.Brokers, source.Topic, []int32{0})

			dataFile := GetTestData(fmt.Sprintf("%s.avro", caseName))
			data, err := os.ReadFile(dataFile)
			Expect(err).To(Succeed())

			// produce data
			WriteBinaryToTopic([][]byte{data}, source.Brokers, source.Topic, 0, 0)

			output, err := Loader.KafkaLoaderEndEOF(configFile, ConfigParams(fmt.Sprintf("schema_path=%s", schemaPath)))
			Expect(err).To(Succeed(), output)

			result := make([]struct {
				EmpId     string
				LastName  string
				FirstName string
				Salary    string
				Salary0   string
				Salary1   string
				Rate      string
				HSalary   string
			}, 0)
			err = TestdbConn.Select(&result, "SELECT empid,lastname,firstname,salary,salary0,salary1,rate,HSalary FROM employee")
			Expect(err).To(BeNil())
			Expect(result).To(HaveLen(1))

			cmd := exec.Command("psql", "testdb", "-c", "SELECT * FROM employee")
			outputBytes, err := cmd.Output()
			Expect(err).To(BeNil())
			fmt.Println(string(outputBytes))
		})

		It("load a sample avro message with standalone schema, message contains decimal fields and bytes_to_base64 is true", func() {
			createTableSQL := `create table employee(
    			empid varchar, 
    			lastname varchar,
    			firstname varchar,
    			commshonly int,
    			salary decimal,
    			salary0 decimal,
    			salary1 decimal,
    			rate decimal, 
    			hsalary decimal,
    			op varchar,
    			ts_ms timestamptz,
    			source_db varchar,
    			source_name varchar,
    			source_ts_ms timestamptz,
    			deleted varchar,
    			dbport varchar);`
			testhelper.AssertQueryRuns(TestdbConn, createTableSQL)
			defer testhelper.AssertQueryRuns(TestdbConn, "drop table if exists employee")

			caseName := "end2end_test_avro_formatter_with_decimal_and_bytes_to_base64"
			schemaPath := GetConfigPath(fmt.Sprintf("%s.avsc", caseName))
			schemaPath, err := filepath.Abs(schemaPath)
			Expect(err).To(Succeed())
			configFile := GetConfigPath(fmt.Sprintf("%s.yml", caseName))
			Expect(err).To(Succeed())
			config := ParseConfigForTestWithProperties(configFile, map[string]string{"schema_path": schemaPath})

			source := &config.Source
			TruncateTopic(source.Brokers, source.Topic, []int32{0})

			dataFile := GetTestData(fmt.Sprintf("%s.avro", caseName))
			data, err := os.ReadFile(dataFile)
			Expect(err).To(Succeed())

			// produce data
			WriteBinaryToTopic([][]byte{data}, source.Brokers, source.Topic, 0, 0)

			output, err := Loader.KafkaLoaderEndEOF(configFile, ConfigParams(fmt.Sprintf("schema_path=%s", schemaPath)))
			Expect(err).To(Succeed(), output)

			result := make([]struct {
				EmpId     string
				LastName  string
				FirstName string
				Salary    string
				Salary0   string
				Salary1   string
				Rate      string
				HSalary   string
			}, 0)
			err = TestdbConn.Select(&result, "SELECT empid,lastname,firstname,salary,salary0,salary1,rate,HSalary FROM employee")
			Expect(err).To(BeNil())
			Expect(result).To(HaveLen(1))
			Expect(result[0].EmpId).To(Equal("emp"))
			Expect(result[0].FirstName).To(Equal("first"))
			Expect(result[0].LastName).To(Equal("last"))
			Expect(result[0].Salary).To(Equal("2800.00"))
			Expect(result[0].Rate).To(Equal("-12345678.00"))
			Expect(result[0].HSalary).To(Equal("987654321.0000000000"))
			Expect(result[0].Salary0).To(Equal("100.00"))
			Expect(result[0].Salary1).To(Equal("-201.00"))
		})

		It("load a sample avro message with standalone schema, message contains union decimal field", func() {
			createTableSQL := `create table employee(
    			empid varchar, 
    			lastname varchar,
    			firstname varchar,
    			commshonly int,
    			salary decimal,
    			salary0 decimal,
    			salary1 decimal,
    			salary2 decimal,
    			rate decimal, 
    			hsalary decimal,
    			op varchar,
    			ts_ms timestamptz,
    			source_db varchar,
    			source_name varchar,
    			source_ts_ms timestamptz,
    			deleted varchar,
    			dbport varchar);`
			testhelper.AssertQueryRuns(TestdbConn, createTableSQL)
			defer testhelper.AssertQueryRuns(TestdbConn, "drop table if exists employee")

			caseName := "end2end_test_avro_formatter_with_decimal_union"
			schemaPath := GetConfigPath(fmt.Sprintf("%s.avsc", caseName))
			schemaPath, err := filepath.Abs(schemaPath)
			Expect(err).To(Succeed())
			configFile := GetConfigPath(fmt.Sprintf("%s.yml", caseName))
			Expect(err).To(Succeed())
			config := ParseConfigForTestWithProperties(configFile, map[string]string{"schema_path": schemaPath})

			source := &config.Source
			TruncateTopic(source.Brokers, source.Topic, []int32{0})

			dataFile := GetTestData(fmt.Sprintf("%s.avro", caseName))
			data, err := os.ReadFile(dataFile)
			Expect(err).To(Succeed())

			// produce data
			WriteBinaryToTopic([][]byte{data}, source.Brokers, source.Topic, 0, 0)

			output, err := Loader.KafkaLoaderEndEOF(configFile, ConfigParams(fmt.Sprintf("schema_path=%s", schemaPath)))
			Expect(err).To(Succeed(), output)

			result := make([]struct {
				EmpId     string
				LastName  string
				FirstName string
				Salary    string
				Salary0   string
				Salary1   string
				Salary2   string
				Rate      string
				HSalary   string
			}, 0)
			err = TestdbConn.Select(&result, "SELECT empid,lastname,firstname,salary,salary0,salary1,salary2,rate,HSalary FROM employee")
			Expect(err).To(BeNil())
			Expect(result).To(HaveLen(1))
			Expect(result[0].EmpId).To(Equal("emp"))
			Expect(result[0].FirstName).To(Equal("first"))
			Expect(result[0].LastName).To(Equal("last"))
			Expect(result[0].Salary).To(Equal("2800.00"))
			Expect(result[0].Rate).To(Equal("-12345678.00"))
			Expect(result[0].HSalary).To(Equal("987654321.0000000000"))
			Expect(result[0].Salary0).To(Equal("100.00"))
			Expect(result[0].Salary1).To(Equal("-201.00"))
			Expect(result[0].Salary2).To(Equal("-602.00"))
		})
	})
})
