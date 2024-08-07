package end2end

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"time"

	"github.com/confluentinc/confluent-kafka-go/kafka"
	"github.com/elodina/go-avro"
	. "github.com/elodina/go-kafka-avro"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/cmd/e2e/testutil"
	"github.com/pivotal/gp-stream-server/common/jobconfig/kafkaconfig"
	. "github.com/pivotal/gp-stream-server/kafkaload/end2end/test_utils"
	"github.com/pivotal/gp-stream-server/utils/db"
	"github.com/pivotal/gp-stream-server/utils/schemaregistry"
	"github.com/pivotal/gp-stream-server/utils/testhelper"
)

const (
	schema  = `{"namespace": "net.elodina.kafka.metrics","type": "record","name": "Timings","fields": [{"name": "id", "type": "long"},{"name": "timings",  "type": {"type":"array", "items": "long"} }]}`
	schema1 = `{"namespace": "net.elodina.kafka.metrics","type": "record","name": "Timings1","fields": [{"name": "id", "type": "string"},{"name": "timings",  "type": {"type":"array", "items": "long"} }]}`
)

func checkAvroShadowOrNot(conn db.GPDBConnection, isShadow bool) {
	version, err := conn.GetGPDBVersion()
	Expect(err).To(BeNil())
	var checkShadowSql string
	if version.Major == 7 {
		checkShadowSql = `SELECT t.ftoptions
FROM pg_foreign_table t,
pg_class c
WHERE c.relname like 'gpkafkaloadext%'
AND t.ftrelid = c.oid;`
	} else {
		checkShadowSql = `SELECT t.fmtopts
FROM pg_catalog.pg_exttable t,
pg_catalog.pg_class c
WHERE c.relname like 'gpkafkaloadext%'
AND t.reloid=c.oid;`
	}

	res := make([]string, 0)
	var result string
	err = conn.Select(&res, checkShadowSql)
	Expect(err).To(BeNil())
	for i := 0; i < len(res); i++ {
		result = result + res[i]
	}
	if isShadow {
		Expect(result).NotTo(ContainSubstring("shadowOrNot:shadowOrNot"))
	} else {
		Expect(result).To(ContainSubstring("shadowOrNot:shadowOrNot"))
	}

	// drop all foreign tables to avoid interference between e2e tests
	testutil.DropExternalTables(conn)

}

func encodeAvroData(schemaName string, records int, schemaURL string, idIsInt bool) []string {
	schema, _ := avro.ParseSchema(schemaName)
	encoder := NewKafkaAvroEncoder(schemaURL)
	var msg []string
	for i := 0; i < records; i++ {
		record := avro.NewGenericRecord(schema)
		if idIsInt {
			record.Set("id", int64(3))
		} else {
			record.Set("id", "xx")
		}
		record.Set("timings", []int64{123456, 654321})
		data, err := encoder.Encode(record)
		if err != nil {
			Fail(err.Error())
		}
		msg = append(msg, string(data))
	}
	return msg
}

func produceAvroData(schemaName string, records int, source *kafkaconfig.ConfigKafkaSource, schemaURL string, idIsInt bool) {
	msg := encodeAvroData(schemaName, records, schemaURL, idIsInt)
	time.Sleep(time.Second)
	WriteToTopic(msg, source.Brokers, source.Topic, 0, 0)
}

func produceInvalidAvroData(records int, config *kafkaconfig.ForeignSourceJobConfig) {
	var msg []string
	b := new(bytes.Buffer)
	b.WriteByte(0xff)
	for i := 0; i < records; i++ {
		msg = append(msg, b.String())
	}
	WriteToTopic(msg, config.Source.Brokers, config.Source.Topic, 0, 0)
}

// Simulate a buggy bytes message produced by Configuring Schema Registry
// See bug report https://github.com/confluentinc/schema-registry/issues/1411
// The bug is worked around by a patch of libserdes.
// See https://github.com/confluentinc/libserdes/pull/24
func produceBuggyBytes(source *kafkaconfig.ConfigKafkaSource, schemaURL string, content string) error {
	magicBytes := []byte{0}
	schema := avro.BytesSchema{}
	schemaRegistry := NewCachedSchemaRegistryClientAuth(schemaURL, nil)
	id, err := schemaRegistry.Register("buggy_bytes", &schema)
	if err != nil {
		return err
	}

	buffer := &bytes.Buffer{}
	_, err = buffer.Write(magicBytes)
	if err != nil {
		return err
	}
	idSlice := make([]byte, 4)
	binary.BigEndian.PutUint32(idSlice, uint32(id))
	_, err = buffer.Write(idSlice)
	if err != nil {
		return err
	}
	buffer.Write([]byte(content))

	WriteToTopic([]string{buffer.String()}, source.Brokers, source.Topic, 0, 0)
	return nil
}

func produceAvroBytesData(source *kafkaconfig.ConfigKafkaSource, schemaURL string,
	id int64, content []byte, innerContent []byte) {
	schemaString := `
{
    "type": "record",
    "name": "bytes_test",
    "fields": [
		{"name": "id", "type": "long"},
		{"name": "string", "type": "string"},
		{"name": "bytes",  "type": "bytes"},
        {
            "name": "inner_record",
            "type": {
                "type": "map",
                "values": {
						"type": "bytes",
						"name": "nested_bytes"
                }
            }
        }
    ]
}
`
	schema, err := avro.ParseSchema(schemaString)
	Expect(err).To(Succeed())
	record := avro.NewGenericRecord(schema)
	record.Set("id", id)
	record.Set("string", "valid_string")
	record.Set("bytes", content)
	record.Set("inner_record", map[string]interface{}{"nested_bytes": innerContent})
	schemaRegistry := NewCachedSchemaRegistryClientAuth(schemaURL, nil)
	_, err = schemaRegistry.Register("bytes_test", schema)
	Expect(err).To(Succeed())
	encoder := NewKafkaAvroEncoder(schemaURL)
	msg, err := encoder.Encode(record)
	Expect(err).To(Succeed())

	WriteToTopic([]string{string(msg)}, source.Brokers, source.Topic, 0, 0)
}

func registerSchema(schemaRegistryURL, schemaFile, topic string) uint32 {
	sr, err := schemaregistry.New(schemaRegistryURL)
	Expect(err).To(Succeed())
	id, err := sr.RegisterSchemaFile(context.Background(), topic, schemaFile)
	Expect(err).To(Succeed())
	return id
}

func fitSchemaRegistry(schemaRegistryURL, schemaFile, topic string, source []byte) []byte {
	id := registerSchema(schemaRegistryURL, schemaFile, topic)
	fmt.Println("schema id:", id)
	target := []byte{0}
	buf := new(bytes.Buffer)
	_ = binary.Write(buf, binary.BigEndian, id)
	target = append(target, buf.Bytes()...)
	target = append(target, source...)
	return target
}

func getCertPath(certFile string) string {
	p, e := filepath.Abs(path.Join(ProjectPath, "cert/", certFile))
	Expect(e).To(Succeed())
	return p
}

var _ = Describe("gpkafka confluent-avro formatter end to end integration tests", func() {

	BeforeEach(func() {
		testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS tbl_confluent_avro;")
		DropHistoryTables(TestdbConn)
	})

	It("load confluent-avro successfully", func() {

		testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_confluent_avro(c1 json);")

		configFile := GetConfigPath("end2end_test_confluent_avro_formatter.yml")
		config := ParseConfigForTest(configFile)

		source := &config.Source
		TruncateTopic(source.Brokers, source.Topic, []int32{0})
		// at this case, changeme will be shadowed as SHADOW_yjJmr0aAgUz2E8jDIpUX4A
		url := "http://gpadmin:changeme@localhost:8081"
		records := 1000
		produceAvroData(schema, records, source, url, true)

		o, err := Loader.KafkaLoaderEndEOF(configFile)
		Expect(err).To(BeNil(), o)
		result := make([]int, 0)
		err = TestdbConn.Select(&result, "SELECT COUNT(*) FROM tbl_confluent_avro")
		Expect(err).To(BeNil())
		Expect(result[0]).To(Equal(records))
	})

	It("load confluent-avro successfully with a long schema registry password", func() {

		testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_confluent_avro(c1 json);")

		configFile := GetConfigPath("end2end_test_confluent_avro_formatter_with_long_password.yml")
		config := ParseConfigForTest(configFile)

		source := &config.Source
		TruncateTopic(source.Brokers, source.Topic, []int32{0})
		/*
		 * at this case, changeme1234567890abcdefghijklmn will be shadowed as
		 * SHADOW_VPDO0N3yv4iN1RpeyPV7vLr9r96JYumK8bHLBKWwK5zdRMgc211VkoToUleDON2B
		 */
		url := "http://longpasswd:changeme1234567890abcdefghijklmn@localhost:8081"
		records := 1000
		produceAvroData(schema, records, source, url, true)

		o, err := Loader.KafkaLoaderEndEOF(configFile)
		Expect(err).To(BeNil(), o)
		result := make([]int, 0)
		err = TestdbConn.Select(&result, "SELECT COUNT(*) FROM tbl_confluent_avro")
		Expect(err).To(BeNil())
		Expect(result[0]).To(Equal(records))
	})

	It("load confluent-avro successfully and set shadow password as false, v2", func() {
		testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_confluent_avro(c1 json);")

		configFile := GetConfigPath("end2end_test_avro_formatter_not_shadow_passwd_v2.yml")
		config := ParseConfigForTest(configFile)

		source := &config.Source
		TruncateTopic(source.Brokers, source.Topic, []int32{0})

		records := 100
		url := "http://shadowOrNot:shadowOrNot@localhost:8081"
		produceAvroData(schema, records, source, url, true)
		_, err := Loader.KafkaLoaderEndEOF(configFile)
		Expect(err).To(BeNil())
		result := make([]int, 0)
		err = TestdbConn.Select(&result, "SELECT COUNT(*) FROM tbl_confluent_avro")
		Expect(err).To(BeNil())
		Expect(result[0]).To(Equal(records))
		checkAvroShadowOrNot(TestdbConn, false)
	})

	It("load confluent-avro successfully and set shadow password as true, v2", func() {
		testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_confluent_avro(c1 json);")

		configFile := GetConfigPath("end2end_test_avro_formatter_shadow_passwd_v2.yml")
		config := ParseConfigForTest(configFile)

		source := &config.Source
		TruncateTopic(source.Brokers, source.Topic, []int32{0})

		records := 100
		url := "http://shadowOrNot:shadowOrNot@localhost:8081"
		produceAvroData(schema, records, source, url, true)
		_, err := Loader.KafkaLoaderEndEOF(configFile)
		Expect(err).To(BeNil())
		result := make([]int, 0)
		err = TestdbConn.Select(&result, "SELECT COUNT(*) FROM tbl_confluent_avro")
		Expect(err).To(BeNil())
		Expect(result[0]).To(Equal(records))
		checkAvroShadowOrNot(TestdbConn, true)
	})

	It("load confluent-avro successfully and set shadow password as false, v3", func() {
		testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_confluent_avro(c1 json);")

		configFile := GetConfigPath("end2end_test_avro_formatter_not_shadow_passwd_v3.yml")
		config := ParseConfigForTest(configFile)

		source := &config.Source
		TruncateTopic(source.Brokers, source.Topic, []int32{0})

		records := 100
		url := "http://shadowOrNot:shadowOrNot@localhost:8081"
		produceAvroData(schema, records, source, url, true)
		_, err := Loader.KafkaLoaderEndEOF(configFile)
		Expect(err).To(BeNil())
		result := make([]int, 0)
		err = TestdbConn.Select(&result, "SELECT COUNT(*) FROM tbl_confluent_avro")
		Expect(err).To(BeNil())
		Expect(result[0]).To(Equal(records))
		checkAvroShadowOrNot(TestdbConn, false)
	})

	It("load confluent-avro successfully and set shadow password as true, v3", func() {
		testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_confluent_avro(c1 json);")

		configFile := GetConfigPath("end2end_test_avro_formatter_shadow_passwd_v3.yml")
		config := ParseConfigForTest(configFile)

		source := &config.Source
		TruncateTopic(source.Brokers, source.Topic, []int32{0})

		records := 100
		url := "http://shadowOrNot:shadowOrNot@localhost:8081"
		produceAvroData(schema, records, source, url, true)
		_, err := Loader.KafkaLoaderEndEOF(configFile)
		Expect(err).To(BeNil())
		result := make([]int, 0)
		err = TestdbConn.Select(&result, "SELECT COUNT(*) FROM tbl_confluent_avro")
		Expect(err).To(BeNil())
		Expect(result[0]).To(Equal(records))
		checkAvroShadowOrNot(TestdbConn, true)
	})

	It("load confluent-avro successfully with ~/.gpss_schema_registry_passwd with a long password for AES_256_CBC", func() {
		err := os.WriteFile("/home/gpadmin/.gpss_schema_registry_passwd", []byte("abcdefghijklmnopqrstuvwxyz0123456789abcdefghijklmnopqrstuvwxyz0123456789"), 0644)
		Expect(err).To(BeNil())

		testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_confluent_avro(c1 json);")

		configFile := GetConfigPath("end2end_test_confluent_avro_formatter.yml")
		config := ParseConfigForTest(configFile)

		source := &config.Source
		TruncateTopic(source.Brokers, source.Topic, []int32{0})
		// at this case, changeme will be shadowed as SHADOW_yjJmr0aAgUz2E8jDIpUX4A
		url := "http://gpadmin:changeme@localhost:8081"
		records := 1000
		produceAvroData(schema, records, source, url, true)

		o, err := Loader.KafkaLoaderEndEOF(configFile)
		Expect(err).To(BeNil(), o)
		result := make([]int, 0)
		err = TestdbConn.Select(&result, "SELECT COUNT(*) FROM tbl_confluent_avro")
		Expect(err).To(BeNil())
		Expect(result[0]).To(Equal(records))

		err = os.Remove("/home/gpadmin/.gpss_schema_registry_passwd")
		Expect(err).To(BeNil())
	})

	It("load confluent-avro successfully with a long schema registry password and ~/.gpss_schema_registry_passwd with a long password for AES_256_CBC", func() {
		err := os.WriteFile("/home/gpadmin/.gpss_schema_registry_passwd", []byte("abcdefghijklmnopqrstuvwxyz0123456789abcdefghijklmnopqrstuvwxyz0123456789"), 0644)
		Expect(err).To(BeNil())

		testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_confluent_avro(c1 json);")

		configFile := GetConfigPath("end2end_test_confluent_avro_formatter.yml")
		config := ParseConfigForTest(configFile)

		source := &config.Source
		TruncateTopic(source.Brokers, source.Topic, []int32{0})
		/*
		 * at this case, changeme1234567890abcdefghijklmn will be shadowed as
		 * SHADOW_VPDO0N3yv4iN1RpeyPV7vLr9r96JYumK8bHLBKWwK5zdRMgc211VkoToUleDON2B
		 */
		url := "http://longpasswd:changeme1234567890abcdefghijklmn@localhost:8081"
		records := 1000
		produceAvroData(schema, records, source, url, true)

		o, err := Loader.KafkaLoaderEndEOF(configFile)
		Expect(err).To(BeNil(), o)
		result := make([]int, 0)
		err = TestdbConn.Select(&result, "SELECT COUNT(*) FROM tbl_confluent_avro")
		Expect(err).To(BeNil())
		Expect(result[0]).To(Equal(records))

		err = os.Remove("/home/gpadmin/.gpss_schema_registry_passwd")
		Expect(err).To(BeNil())
	})

	It("load confluent-avro successfully, number of error lines less than error limit", func() {

		testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_confluent_avro(c1 json);")

		configFile := GetConfigPath("end2end_test_confluent_avro_ignore_error.yml")
		config := ParseConfigForTest(configFile)

		source := &config.Source
		TruncateTopic(source.Brokers, source.Topic, []int32{0})

		errorLimit, _ := strconv.Atoi(config.Input.ErrorLimit.String())
		records := 100
		url := "http://gpadmin:changeme@localhost:8081"
		produceAvroData(schema, records, source, url, true)
		produceInvalidAvroData(errorLimit-1, config)
		_, err := Loader.KafkaLoaderEndEOF(configFile)
		Expect(err).To(BeNil())
		result := make([]int, 0)
		err = TestdbConn.Select(&result, "SELECT COUNT(*) FROM tbl_confluent_avro")
		Expect(err).To(BeNil())
		Expect(result[0]).To(Equal(records))
	})
	It("load invalid avro data and reports error", func() {

		testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_confluent_avro(c1 json);")

		configFile := GetConfigPath("end2end_test_confluent_avro_invalid_data.yml")
		config := ParseConfigForTest(configFile)

		source := &config.Source
		TruncateTopic(source.Brokers, source.Topic, []int32{0})
		produceInvalidAvroData(1, config)
		output, err := Loader.KafkaLoaderEndEOF(configFile)
		Expect(err).NotTo(BeNil())
		Expect(string(output)).To(ContainSubstring("Deserialize avro data failed, got error from libserdes"))
		result := make([]int, 0)
		err = TestdbConn.Select(&result, "SELECT COUNT(*) FROM tbl_confluent_avro")
		Expect(err).To(Succeed())
		Expect(result[0]).To(Equal(0))
	})
	It("load confluent-avro successfully, number of error lines equals error limit", func() {

		testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_confluent_avro(c1 json);")

		configFile := GetConfigPath("end2end_test_confluent_avro_formatter.yml")
		config := ParseConfigForTest(configFile)

		source := &config.Source
		TruncateTopic(source.Brokers, source.Topic, []int32{0})

		errorLimit, _ := strconv.Atoi(config.Input.ErrorLimit.String())
		records := 100
		url := "http://gpadmin:changeme@localhost:8081"
		produceAvroData(schema, records, source, url, true)

		produceInvalidAvroData(errorLimit, config)
		_, err := Loader.KafkaLoaderEndEOF(configFile)
		Expect(err).NotTo(BeNil())
		result := make([]int, 0)
		err = TestdbConn.Select(&result, "SELECT COUNT(*) FROM tbl_confluent_avro")
		Expect(err).To(BeNil())
		Expect(result[0]).To(Equal(0))
	})

	It("Different schema id of avro data can load successfully ", func() {

		testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_confluent_avro(c1 json);")

		configFile := GetConfigPath("end2end_test_confluent_avro_formatter.yml")
		config := ParseConfigForTest(configFile)

		source := &config.Source
		TruncateTopic(source.Brokers, source.Topic, []int32{0})
		url := "http://gpadmin:changeme@localhost:8081"
		records := 100
		produceAvroData(schema, records, source, url, true)
		produceAvroData(schema1, records, source, url, false)

		_, err := Loader.KafkaLoaderEndEOF(configFile)
		Expect(err).To(BeNil())
		result := make([]int, 0)
		err = TestdbConn.Select(&result, "SELECT COUNT(*) FROM tbl_confluent_avro")
		Expect(err).To(BeNil())
		Expect(result[0]).To(Equal(200))
	})

	It("Invalid schema URL", func() {

		testhelper.AssertQueryRuns(TestdbConn, "DROP EXTERNAL TABLE IF EXISTS tbl_confluent_avro_invalid_schema_url;")
		testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_confluent_avro_invalid_schema_url(c1 json);")

		configFile := GetConfigPath("end2end_test_confluent_invalid_schema.yml")
		config := ParseConfigForTest(configFile)

		source := &config.Source
		TruncateTopic(source.Brokers, source.Topic, []int32{0})

		records := 100
		url := "http://gpadmin:changeme@localhost:8081"
		produceAvroData(schema, records, source, url, true)

		_, err := Loader.KafkaLoaderEndEOF(configFile)
		Expect(err).NotTo(BeNil())
		result := make([]int, 0)
		err = TestdbConn.Select(&result, "SELECT COUNT(*) FROM tbl_confluent_avro_invalid_schema_url")
		Expect(err).To(BeNil())
		Expect(result[0]).To(Equal(0))
	})

	It("Long schema url which contains valid schema url", func() {
		testhelper.AssertQueryRuns(TestdbConn, "DROP EXTERNAL TABLE IF EXISTS tbl_confluent_avro_long_schema;")

		testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_confluent_avro_long_schema(c1 json);")

		configFile := GetConfigPath("end2end_test_confluent_long_valid_schema.yml")
		config := ParseConfigForTest(configFile)
		source := &config.Source
		TruncateTopic(source.Brokers, source.Topic, []int32{0})

		records := 100
		url := "http://gpadmin:changeme@localhost:8081"
		produceAvroData(schema, records, source, url, true)

		_, err := Loader.KafkaLoaderEndEOF(configFile)
		Expect(err).To(BeNil())
		result := make([]int, 0)
		err = TestdbConn.Select(&result, "SELECT COUNT(*) FROM tbl_confluent_avro_long_schema")
		Expect(err).To(BeNil())
		Expect(result[0]).To(Equal(100))
	})

	It("Buggy bytes message for MPP-30553,  (missing length in avro message body)", func() {
		testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_confluent_avro(c1 json);")

		configFile := GetConfigPath("end2end_test_confluent_avro_formatter.yml")
		config := ParseConfigForTest(configFile)
		source := &config.Source
		TruncateTopic(source.Brokers, source.Topic, []int32{0})
		url := "http://gpadmin:changeme@localhost:8081"
		err := produceBuggyBytes(source, url, `{"id": 1}`)
		Expect(err).To(Succeed())

		_, err = Loader.KafkaLoaderEndEOF(configFile)
		Expect(err).To(BeNil())
		result := make([]struct {
			C1 string
		}, 0)
		err = TestdbConn.Select(&result, "SELECT * FROM tbl_confluent_avro")
		Expect(err).To(BeNil())
		Expect(result[0].C1).To(Equal(`"{\"id\": 1}"`))
	})

	It("Load fails immediately for dirty avro message", func() {
		testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_confluent_avro(c1 json);")

		configFile := GetConfigPath("end2end_test_confluent_avro_formatter.yml")
		config := ParseConfigForTest(configFile)

		source := &config.Source
		TruncateTopic(source.Brokers, source.Topic, []int32{0})
		url := "http://gpadmin:changeme@localhost:8081"
		records := 100
		produceAvroData(schema, records, source, url, true)
		WriteToTopic([]string{"dirty avro message"}, config.Source.Brokers,
			config.Source.Topic, 0, kafka.OffsetBeginning)

		o, err := Loader.KafkaLoaderEndEOF(configFile)
		Expect(err).NotTo(BeNil())
		Expect(o).To(ContainSubstring("Deserialize avro data failed"))
		result := make([]int, 0)
		err = TestdbConn.Select(&result, "SELECT COUNT(*) FROM tbl_confluent_avro")
		Expect(err).To(BeNil())
		Expect(result[0]).To(Equal(0))
	})

	It("load a sample avro message with schema registry, message contains decimal fields", func() {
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

		caseName := "end2end_test_confluent_avro_formatter_with_decimal"
		schemaPath := GetConfigPath(fmt.Sprintf("%s.avsc", caseName))
		schemaPath, err := filepath.Abs(schemaPath)
		Expect(err).To(Succeed())
		configFile := GetConfigPath(fmt.Sprintf("%s.yml", caseName))
		Expect(err).To(Succeed())
		config := ParseConfigForTest(configFile)

		source := &config.Source
		TruncateTopic(source.Brokers, source.Topic, []int32{0})

		dataFile := GetTestData(fmt.Sprintf("%s.avro", caseName))
		data, err := os.ReadFile(dataFile)
		Expect(err).To(Succeed())

		// produce data
		schemaRegistry := "http://gpadmin:changeme@localhost:8081"
		data = fitSchemaRegistry(schemaRegistry, schemaPath, source.Topic, data)
		WriteBinaryToTopic([][]byte{data}, source.Brokers, source.Topic, 0, 0)

		output, err := Loader.KafkaLoaderEndEOF(configFile)
		Expect(err).To(Succeed(), output)

		result := make([]struct {
			EmpId     string
			FirstName string
			LastName  string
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

	Context("Avro record with bytes member", func() {
		var testAvroBytesJSONOutput = func(configName string, result interface{}) {
			configFile := GetConfigPath(configName)
			config := ParseConfigForTest(configFile)
			source := &config.Source
			TruncateTopic(source.Brokers, source.Topic, []int32{0})

			url := "http://gpadmin:changeme@localhost:8081"
			produceAvroBytesData(source, url, int64(1), []byte{'a', 'b', 'c', 'd'}, []byte{'a', 'b', 0, 'd'})

			o, err := Loader.KafkaLoaderEndEOF(configFile)
			Expect(err).To(BeNil(), o)
			err = TestdbConn.Select(result, "SELECT * FROM tbl_confluent_avro")
			Expect(err).To(BeNil())
		}

		It("as string", func() {
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_confluent_avro(c1 json);")
			result := make([]struct {
				C1 string
			}, 0)
			testAvroBytesJSONOutput("end2end_test_confluent_avro_bytes.yml", &result)
			Expect(result).To(HaveLen(1))
			r := result[0].C1
			// bytes "ab\0d" will be cut to "ab"
			Expect(r).To(MatchJSON(`
{"id": 1, "bytes": "abcd", "string": "valid_string", "inner_record": {"nested_bytes": "ab"}}`))
		})

		It("convert to base64 string", func() {
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_confluent_avro(c1 json);")
			result := make([]struct {
				C1 string
			}, 0)
			testAvroBytesJSONOutput("end2end_test_confluent_avro_bytes_base64.yml", &result)
			Expect(result).To(HaveLen(1))
			r := result[0].C1
			Expect(r).To(MatchJSON(`
{"id": 1, "bytes": "YWJjZA==", "string": "valid_string", "inner_record": {"nested_bytes": "YWIAZA=="}}`))
		})

		It("save to bytea field by single container", func() {
			result := make([]struct {
				ID     int
				Bytes1 []byte
				Bytes2 []byte
			}, 0)

			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_confluent_avro(id int, bytes1 bytea, bytes2 bytea);")
			testAvroBytesJSONOutput("end2end_test_confluent_avro_bytes_to_bytea.yml", &result)
			Expect(result).To(HaveLen(1))
			r := result[0]
			Expect(r.Bytes1).To(Equal([]byte{'a', 'b', 'c', 'd'}))
			Expect(r.Bytes2).To(Equal([]byte{'a', 'b', 0, 'd'}))
		})

		It("save to bytea field by multi container", func() {
			result := make([]struct {
				ID     int
				Bytes1 []byte
				Bytes2 []byte
			}, 0)

			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_confluent_avro(id int, bytes1 bytea, bytes2 bytea);")
			testAvroBytesJSONOutput("end2end_test_confluent_avro_bytes_to_bytea_multi.yml", &result)
			Expect(result).To(HaveLen(1))
			r := result[0]
			Expect(r.Bytes1).To(Equal([]byte{'a', 'b', 'c', 'd'}))
			Expect(r.Bytes2).To(Equal([]byte{'a', 'b', 0, 'd'}))
		})
	})

	/*
	* We test bad schema registy urls and good ones.
	* As libserdes caches the schema after it gets
	* the schema successfully with the schema name.
	* So in this test, we firstly test the bad urls,
	* then test the good urls. Please don't put the
	* bad urls test cases after the good ones.
	* And we use local schema names schemaa and shcemab
	* for the test instead of schema and schema1 which
	* might have been used in other cases and cached in
	* the libserdes.
	 */
	It("Schema registry url ends with slash ", func() {

		schemaa := `{"namespace": "net.elodina.kafka.metrics","type": "record","name": "Timings_a","fields": [{"name": "id", "type": "long"},{"name": "timings",  "type": {"type":"array", "items": "long"} }]}`
		schemab := `{"namespace": "net.elodina.kafka.metrics","type": "record","name": "Timings_b","fields": [{"name": "id", "type": "string"},{"name": "timings",  "type": {"type":"array", "items": "long"} }]}`

		testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_confluent_avro(c1 json);")

		configFile := GetConfigPath("end2end_test_schema_registry_url.yml")
		//originConfig is the original config file without properties
		originConfigFile := GetConfigPath("end2end_test_schema_registry_url_without_var.yml")
		config := ParseConfigForTest(originConfigFile)

		source := &config.Source
		TruncateTopic(source.Brokers, source.Topic, []int32{0})
		url := "http://gpadmin:changeme@localhost:8081"
		records := 100
		produceAvroData(schemaa, records, source, url, true)

		output, err := Loader.KafkaLoaderEndEOF(configFile, ConfigParams("schema_url=http://localhost:8080/x/"))
		Expect(err).NotTo(BeNil(), output)

		output, err = Loader.KafkaLoaderEndEOF(configFile, ConfigParams("schema_url=///"))
		Expect(err).NotTo(BeNil(), output)

		output, err = Loader.KafkaLoaderEndEOF(configFile, ConfigParams("schema_url=http://gpadmin:changeme@localhost:8081/"))
		Expect(err).Should(BeNil(), output)
		result := make([]int, 0)
		err = TestdbConn.Select(&result, "SELECT COUNT(*) FROM tbl_confluent_avro")
		Expect(err).To(BeNil())
		Expect(result[0]).To(Equal(100))

		produceAvroData(schemab, records, source, url, false)
		output, err = Loader.KafkaLoaderEndEOF(configFile, ConfigParams("schema_url=http://gpadmin:changeme@localhost:8081///"))
		Expect(err).Should(BeNil(), output)
		result = make([]int, 0)
		err = TestdbConn.Select(&result, "SELECT COUNT(*) FROM tbl_confluent_avro")
		Expect(err).To(BeNil())
		Expect(result[0]).To(Equal(200))
	})

	Context("SSL schema registry test", func() {
		const records = 1
		var testSslFunc = func(schemaUrl string, ca string, cert string, key string, tlsVer string) (output string, err error) {
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_confluent_avro(c1 json);")
			caPath := ""
			certPath := ""
			keyPath := ""
			if len(ca) > 0 {
				caPath = getCertPath(ca)
			}
			if len(cert) > 0 {
				certPath = getCertPath(cert)
			}
			if len(key) > 0 {
				keyPath = getCertPath(key)
			}

			configFile := GetConfigPath("end2end_test_confluent_avro_formatter_ssl_registry.yml")
			config := ParseConfigForTestWithProperties(configFile, map[string]string{
				"registry_addr": schemaUrl,
				"ca_path":       caPath,
				"cert_path":     certPath,
				"key_path":      keyPath,
				"tls_ver":       tlsVer,
			})
			source := &config.Source
			TruncateTopic(source.Brokers, source.Topic, []int32{0})
			url := "http://gpadmin:changeme@localhost:8081"
			produceAvroData(schema, records, source, url, true)

			regAddrArg := fmt.Sprintf("registry_addr=%s", schemaUrl)
			caPathArg := fmt.Sprintf("ca_path=%s", caPath)
			certPathArg := fmt.Sprintf("cert_path=%s", certPath)
			keyPathArg := fmt.Sprintf("key_path=%s", keyPath)
			tlsVerArg := fmt.Sprintf("tls_ver=%s", tlsVer)
			output, err = Loader.KafkaLoaderEndEOF(configFile, ConfigParams(
				regAddrArg, caPathArg, certPathArg, keyPathArg, tlsVerArg))
			return
		}

		It("Without client auth, successful", func() {
			o, err := testSslFunc("https://localhost:8082", "schema-registry/ca.crt", "", "", "")
			Expect(err).To(BeNil(), o)
			result := make([]int, 0)
			err = TestdbConn.Select(&result, "SELECT COUNT(*) FROM tbl_confluent_avro")
			Expect(err).To(BeNil())
			Expect(result[0]).To(Equal(records))
		})

		It("With client auth, successful", func() {
			o, err := testSslFunc("https://localhost:8083", "schema-registry/ca.crt", "", "", "")
			Expect(err).To(HaveOccurred(), o)
		})

		It("With client auth, successful", func() {
			o, err := testSslFunc("https://localhost:8083",
				"schema-registry/ca.crt", "schema-registry/localhostca.crt", "schema-registry/localhostca.key", "")
			Expect(err).To(BeNil(), o)
			result := make([]int, 0)
			err = TestdbConn.Select(&result, "SELECT COUNT(*) FROM tbl_confluent_avro")
			Expect(err).To(BeNil())
			Expect(result[0]).To(Equal(records))
		})

		It("With client auth, missing ca, fail", func() {
			o, err := testSslFunc("https://localhost:8083",
				"", "schema-registry/localhostca.crt", "schema-registry/localhostca.key", "")
			Expect(err).To(HaveOccurred(), o)
		})

		It("With client auth, missing cert, fail", func() {
			o, err := testSslFunc("https://localhost:8083",
				"schema-registry/ca.crt", "", "schema-registry/localhostca.key", "")
			Expect(err).To(HaveOccurred(), o)
		})

		It("With client auth, missing key, fail", func() {
			o, err := testSslFunc("https://localhost:8083",
				"schema-registry/ca.crt", "schema-registry/localhostca.crt", "", "")
			Expect(err).To(HaveOccurred(), o)
		})

		It("With client auth, error ca, fail", func() {
			o, err := testSslFunc("https://localhost:8083",
				"schema-registry/ca.crt-non-exist", "schema-registry/localhostca.crt", "schema-registry/localhostca.key", "")
			Expect(err).To(HaveOccurred(), o)
		})

		It("With client auth, error cert, fail", func() {
			o, err := testSslFunc("https://localhost:8083",
				"schema-registry/ca.crt", "schema-registry/localhostca.crt-non-exists", "schema-registry/localhostca.key", "")
			Expect(err).To(HaveOccurred(), o)
		})

		It("With client auth, error key, fail", func() {
			o, err := testSslFunc("https://localhost:8083",
				"schema-registry/ca.crt", "schema-registry/localhostca.crt", "schema-registry/localhostca.key-non-exist", "")
			Expect(err).To(HaveOccurred(), o)
		})

		// NOTE: In the testing environment, confluent registry service only works with TLS1.2. Although
		// TLSv1.0 TLSv1.1 is put in the config for ssl.enabled.protocols. This is caused by jetty. See:
		// http://jetty.4.x6.nabble.com/TLSv1-and-TLSv1-1-are-disabled-by-Jetty-10-td4968508.html
		// TLSv1.3 doesn't work in our testing environment as well, see:
		// https://cwiki.apache.org/confluence/display/KAFKA/KIP-573%3A+Enable+TLSv1.3+by+default
		It("Without client auth, client min tls 1.0, successful", func() {
			o, err := testSslFunc("https://localhost:8082", "schema-registry/ca.crt", "", "", "1.0")
			Expect(err).To(BeNil(), o)
			result := make([]int, 0)
			err = TestdbConn.Select(&result, "SELECT COUNT(*) FROM tbl_confluent_avro")
			Expect(err).To(BeNil())
			Expect(result[0]).To(Equal(records))
		})

		It("Without client auth, client min tls 3.1415926, fail", func() {
			o, err := testSslFunc("https://localhost:8082", "schema-registry/ca.crt", "", "", "3.1415926")
			Expect(err).To(HaveOccurred(), o)
		})
	})
})
