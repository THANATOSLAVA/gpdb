package end2end

import (
	"bytes"
	"fmt"
	"math/rand"
	"os"
	"regexp"

	"github.com/elodina/go-avro"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	. "github.com/pivotal/gp-stream-server/kafkaload/end2end/test_utils"
	"github.com/pivotal/gp-stream-server/utils/db"
	"github.com/pivotal/gp-stream-server/utils/testhelper"
)

func genRandomString() string {
	data := make([]byte, 16)
	rand.Read(data)
	return string(data)
}

func genAvroWithSchamaPath(schemaStr string, data []interface{}) ([]*bytes.Buffer, string) {
	file, err := os.CreateTemp("", "*.asc")
	Expect(err).To(Succeed())
	_, err = file.Write([]byte(schemaStr))
	Expect(err).To(Succeed())
	err = file.Close()
	Expect(err).To(Succeed())

	schema, err := avro.ParseSchema(schemaStr)
	Expect(err).To(Succeed())
	writer := avro.NewSpecificDatumWriter()
	writer.SetSchema(schema)
	ret := []*bytes.Buffer{}
	for _, d := range data {
		buf := new(bytes.Buffer)
		encoder := avro.NewBinaryEncoder(buf)
		err = writer.Write(d, encoder)
		Expect(err).To(Succeed())
		ret = append(ret, buf)
	}
	return ret, file.Name()
}

func checkAvroShadow(conn db.GPDBConnection) {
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
	err = conn.Select(&res, checkShadowSql)
	Expect(err).To(BeNil())
	for i := 0; i < len(res); i++ {
		Expect(res[i]).NotTo(ContainSubstring("gpadmin:changeme"))
		Expect(res[i]).NotTo(ContainSubstring("longpasswd:changeme1234567890abcdefghijklmn"))
	}

}

var _ = Describe("gpkafka key value formatter end to end integration tests", func() {
	BeforeEach(func() {
		DropHistoryTables(TestdbConn)
	})
	Describe("loading with only key", func() {
		It("load csv using key", func() {
			testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS tbl_kafka_key_csv;")
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_kafka_key_csv(c1 int, c2 text);")

			configFile := GetConfigPath("end2end_test_kafka_key_csv.yml")
			config := ParseConfigForTest(configFile)
			source := &config.Source
			TruncateTopic(source.Brokers, source.Topic, []int32{0})

			WriteToTopicWithKey([]string{genRandomString()}, []string{"3,aaa"}, source.Brokers, source.Topic, 0, 0)
			_, err := Loader.KafkaLoaderEndEOF(configFile)
			Expect(err).To(BeNil())

			var result []struct {
				C1 int
				C2 string
			}

			sql := "SELECT c1,c2 FROM tbl_kafka_key_csv"
			if err := TestdbConn.Select(&result, sql); err != nil {
				Fail(fmt.Sprintf("Failed to execute SQL: %s. %v", sql, err))
			}
			Expect(len(result)).To(Equal(1))
			Expect(result[0].C1).To(Equal(3))
			Expect(result[0].C2).To(Equal("aaa"))
		})

		It("load delimited using key", func() {
			testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS tbl_kafka_key_delimited;")
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_kafka_key_delimited(c1 int, c2 text);")

			configFile := GetConfigPath("end2end_test_kafka_key_delimited.yml")
			config := ParseConfigForTest(configFile)
			source := &config.Source
			TruncateTopic(source.Brokers, source.Topic, []int32{0})

			WriteToTopicWithKey([]string{genRandomString()}, []string{`3|aaa`}, source.Brokers, source.Topic, 0, 0)
			_, err := Loader.KafkaLoaderEndEOF(configFile)
			Expect(err).To(BeNil())

			var result []struct {
				C1 int
				C2 string
			}
			sql := "SELECT c1,c2 FROM tbl_kafka_key_delimited"
			if err := TestdbConn.Select(&result, sql); err != nil {
				Fail(fmt.Sprintf("Failed to execute SQL: %s. %v", sql, err))
			}
			Expect(len(result)).To(Equal(1))
			Expect(result[0].C1).To(Equal(3))
			Expect(result[0].C2).To(Equal("aaa"))
		})

		It("load multi line delimited using key", func() {
			testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS tbl_kafka_key_delimited;")
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_kafka_key_delimited(c1 int, c2 text);")

			configFile := GetConfigPath("end2end_test_kafka_key_delimited.yml")
			config := ParseConfigForTest(configFile)
			source := &config.Source
			TruncateTopic(source.Brokers, source.Topic, []int32{0})

			WriteToTopicWithKey([]string{genRandomString()}, []string{"3|aaa\n4|bbb"}, source.Brokers, source.Topic, 0, 0)
			_, err := Loader.KafkaLoaderEndEOF(configFile)
			Expect(err).To(BeNil())

			var result []struct {
				C1 int
				C2 string
			}
			sql := "SELECT c1,c2 FROM tbl_kafka_key_delimited"
			if err := TestdbConn.Select(&result, sql); err != nil {
				Fail(fmt.Sprintf("Failed to execute SQL: %s. %v", sql, err))
			}
			Expect(len(result)).To(Equal(2))
			Expect(result[0].C1).To(Equal(3))
			Expect(result[0].C2).To(Equal("aaa"))
			Expect(result[1].C1).To(Equal(4))
			Expect(result[1].C2).To(Equal("bbb"))
		})

		It("load multi line delimited with quote using key", func() {
			testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS tbl_kafka_key_delimited;")
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_kafka_key_delimited(c1 int, c2 text);")

			configFile := GetConfigPath("end2end_test_kafka_key_delimited_with_quote.yml")
			config := ParseConfigForTest(configFile)
			source := &config.Source
			TruncateTopic(source.Brokers, source.Topic, []int32{0})

			WriteToTopicWithKey([]string{genRandomString()}, []string{"&3&|||&aaa@&&*\n&4&|||&bbb@@&"}, source.Brokers, source.Topic, 0, 0)
			_, err := Loader.KafkaLoaderEndEOF(configFile)
			Expect(err).To(BeNil())

			var result []struct {
				C1 int
				C2 string
			}
			sql := "SELECT c1,c2 FROM tbl_kafka_key_delimited"
			if err := TestdbConn.Select(&result, sql); err != nil {
				Fail(fmt.Sprintf("Failed to execute SQL: %s. %v", sql, err))
			}
			Expect(len(result)).To(Equal(2))
			Expect(result[0].C1).To(Equal(3))
			Expect(result[0].C2).To(Equal("aaa&"))
			Expect(result[1].C1).To(Equal(4))
			Expect(result[1].C2).To(Equal("bbb@"))
		})

		It("load multi line delimited with quote bad data using key", func() {
			testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS tbl_kafka_key_delimited;")
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_kafka_key_delimited(c1 int, c2 text);")

			configFile := GetConfigPath("end2end_test_kafka_key_delimited_with_quote.yml")
			config := ParseConfigForTest(configFile)
			source := &config.Source
			TruncateTopic(source.Brokers, source.Topic, []int32{0})

			WriteToTopicWithKey([]string{genRandomString()}, []string{"&aaa&|||&aaa@&&*\n&bbb&|||&bbb@*\n&"}, source.Brokers, source.Topic, 0, 0)
			s, _ := Loader.KafkaLoaderEndEOF(configFile)
			m, err := regexp.MatchString("invalid input syntax for .*integer: \"aaa\"", s)
			Expect(m).To(BeTrue())
			Expect(err).To(Succeed())
		})

		It("load multi line delimited using key and value, should be error", func() {
			testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS tbl_kafka_key_delimited;")
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_kafka_key_delimited(c1 int, c2 text, c3 int, c4 text);")

			configFile := GetConfigPath("end2end_test_kafka_key_value_multi_line_delimited.yml")
			config := ParseConfigForTest(configFile)
			source := &config.Source
			TruncateTopic(source.Brokers, source.Topic, []int32{0})

			WriteToTopicWithKey([]string{"3|ccc\n4|ddd\n"}, []string{"1|aaa\n2|bbb\n"}, source.Brokers, source.Topic, 0, 0)
			s, err := Loader.KafkaLoaderEndEOF(configFile)
			Expect(err).To(HaveOccurred())
			Expect(s).To(ContainSubstring("unpack_delimited: Column mismatch, index:2 >= nColumns:2, more columns than expect"))
		})

		It("load json using key", func() {
			testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS tbl_kafka_key_json;")
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_kafka_key_json(c1 json);")

			configFile := GetConfigPath("end2end_test_kafka_key_json.yml")
			config := ParseConfigForTest(configFile)
			source := &config.Source
			TruncateTopic(source.Brokers, source.Topic, []int32{0})

			json := `{"a":1}`
			WriteToTopicWithKey([]string{genRandomString()}, []string{json}, source.Brokers, source.Topic, 0, 0)
			_, err := Loader.KafkaLoaderEndEOF(configFile)
			Expect(err).To(BeNil())

			var result []struct {
				C1 string
			}
			sql := "SELECT c1 FROM tbl_kafka_key_json"
			if err := TestdbConn.Select(&result, sql); err != nil {
				Fail(fmt.Sprintf("Failed to execute SQL: %s. %v", sql, err))
			}
			Expect(len(result)).To(Equal(1))
			Expect(result[0].C1).To(Equal(json))
		})
	})

	Describe("loading with only value", func() {
		It("load csv using value", func() {
			testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS tbl_kafka_value_csv;")
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_kafka_value_csv(c1 int, c2 text);")

			configFile := GetConfigPath("end2end_test_kafka_value_csv.yml")
			config := ParseConfigForTest(configFile)
			source := &config.Source
			TruncateTopic(source.Brokers, source.Topic, []int32{0})

			WriteToTopic([]string{"3,aaa"}, source.Brokers, source.Topic, 0, 0)
			_, err := Loader.KafkaLoaderEndEOF(configFile)
			Expect(err).To(BeNil())

			var result []struct {
				C1 int
				C2 string
			}

			sql := "SELECT c1,c2 FROM tbl_kafka_value_csv"
			if err := TestdbConn.Select(&result, sql); err != nil {
				Fail(fmt.Sprintf("Failed to execute SQL: %s. %v", sql, err))
			}
			Expect(len(result)).To(Equal(1))
			Expect(result[0].C1).To(Equal(3))
			Expect(result[0].C2).To(Equal("aaa"))
		})

		It("load delimited using value", func() {
			testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS tbl_kafka_value_delimited;")
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_kafka_value_delimited(c1 int, c2 text);")

			configFile := GetConfigPath("end2end_test_kafka_value_delimited.yml")
			config := ParseConfigForTest(configFile)
			source := &config.Source
			TruncateTopic(source.Brokers, source.Topic, []int32{0})

			WriteToTopic([]string{`3|aaa`}, source.Brokers, source.Topic, 0, 0)
			_, err := Loader.KafkaLoaderEndEOF(configFile)
			Expect(err).To(BeNil())

			var result []struct {
				C1 int
				C2 string
			}

			sql := "SELECT c1,c2 FROM tbl_kafka_value_delimited"
			if err := TestdbConn.Select(&result, sql); err != nil {
				Fail(fmt.Sprintf("Failed to execute SQL: %s. %v", sql, err))
			}
			Expect(len(result)).To(Equal(1))
			Expect(result[0].C1).To(Equal(3))
			Expect(result[0].C2).To(Equal("aaa"))
		})

		It("load multi line delimited using value", func() {
			testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS tbl_kafka_value_delimited;")
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_kafka_value_delimited(c1 int, c2 text);")

			configFile := GetConfigPath("end2end_test_kafka_value_delimited.yml")
			config := ParseConfigForTest(configFile)
			source := &config.Source
			TruncateTopic(source.Brokers, source.Topic, []int32{0})

			WriteToTopic([]string{"3|aaa\n4|bbb"}, source.Brokers, source.Topic, 0, 0)
			_, err := Loader.KafkaLoaderEndEOF(configFile)
			Expect(err).To(BeNil())

			var result []struct {
				C1 int
				C2 string
			}

			sql := "SELECT c1,c2 FROM tbl_kafka_value_delimited"
			if err := TestdbConn.Select(&result, sql); err != nil {
				Fail(fmt.Sprintf("Failed to execute SQL: %s. %v", sql, err))
			}
			Expect(len(result)).To(Equal(2))
			Expect(result[0].C1).To(Equal(3))
			Expect(result[0].C2).To(Equal("aaa"))
			Expect(result[1].C1).To(Equal(4))
			Expect(result[1].C2).To(Equal("bbb"))
		})

		It("load multi line delimited with quote using value", func() {
			testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS tbl_kafka_value_delimited;")
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_kafka_value_delimited(c1 int, c2 text);")

			configFile := GetConfigPath("end2end_test_kafka_value_delimited_with_quote.yml")
			config := ParseConfigForTest(configFile)
			source := &config.Source
			TruncateTopic(source.Brokers, source.Topic, []int32{0})

			WriteToTopic([]string{"&3&|||&aaa@&&*\n&4&|||&bbb@@&"}, source.Brokers, source.Topic, 0, 0)
			_, err := Loader.KafkaLoaderEndEOF(configFile)
			Expect(err).To(BeNil())

			var result []struct {
				C1 int
				C2 string
			}

			sql := "SELECT c1,c2 FROM tbl_kafka_value_delimited"
			if err := TestdbConn.Select(&result, sql); err != nil {
				Fail(fmt.Sprintf("Failed to execute SQL: %s. %v", sql, err))
			}
			Expect(len(result)).To(Equal(2))
			Expect(result[0].C1).To(Equal(3))
			Expect(result[0].C2).To(Equal("aaa&"))
			Expect(result[1].C1).To(Equal(4))
			Expect(result[1].C2).To(Equal("bbb@"))
		})

		It("load multi line delimited with quote bad data using value", func() {
			testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS tbl_kafka_value_delimited;")
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_kafka_value_delimited(c1 int, c2 text);")

			configFile := GetConfigPath("end2end_test_kafka_value_delimited_with_quote.yml")
			config := ParseConfigForTest(configFile)
			source := &config.Source
			TruncateTopic(source.Brokers, source.Topic, []int32{0})

			WriteToTopic([]string{"&aaa&|||&aaa@&&*\n&bbb&|||&bbb@*\n&"}, source.Brokers, source.Topic, 0, 0)
			s, _ := Loader.KafkaLoaderEndEOF(configFile)
			m, err := regexp.MatchString("invalid input syntax for .*integer: \"aaa\"", s)
			Expect(m).To(BeTrue())
			Expect(err).To(Succeed())
		})

		It("load json using value", func() {
			testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS tbl_kafka_value_json;")
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_kafka_value_json(c1 json);")

			configFile := GetConfigPath("end2end_test_kafka_value_json.yml")
			config := ParseConfigForTest(configFile)
			source := &config.Source
			TruncateTopic(source.Brokers, source.Topic, []int32{0})

			json := `{"a":1}`
			WriteToTopic([]string{json}, source.Brokers, source.Topic, 0, 0)
			_, err := Loader.KafkaLoaderEndEOF(configFile)
			Expect(err).To(BeNil())

			var result []struct {
				C1 string
			}
			sql := "SELECT c1 FROM tbl_kafka_value_json"
			if err := TestdbConn.Select(&result, sql); err != nil {
				Fail(fmt.Sprintf("Failed to execute SQL: %s. %v", sql, err))
			}
			Expect(len(result)).To(Equal(1))
			Expect(result[0].C1).To(Equal(json))
		})
	})

	Describe("loading with both key and value", func() {
		It("load key value json successfully", func() {
			testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS tbl_kafka_kv_json;")
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_kafka_kv_json(c1 json, c2 json);")

			configFile := GetConfigPath("end2end_test_kafka_key_value.yml")
			config := ParseConfigForTest(configFile)
			source := &config.Source
			TruncateTopic(source.Brokers, source.Topic, []int32{0})

			records := 1000
			messages := make([]string, records)
			keys := make([]string, records)
			for i := 0; i < records; i++ {
				keys[i] = fmt.Sprintf(`{"key_%v" : %v}`, i, i)
				messages[i] = fmt.Sprintf(`{"value_%v" : %v}`, i, i)
			}
			WriteToTopicWithKey(messages, keys, source.Brokers, source.Topic, 0, 0)
			rep, err := Loader.KafkaLoaderEndEOF(configFile)
			Expect(err).To(BeNil())
			fmt.Printf("got response: %v", rep)

			result := make([]int, 0)
			err = TestdbConn.Select(&result, "SELECT COUNT(*) FROM tbl_kafka_kv_json")
			Expect(err).To(BeNil())
			Expect(result[0]).To(Equal(records))
		})
		It("load key value json successfully with null", func() {
			testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS tbl_kafka_kv_json;")
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_kafka_kv_json(c1 json, c2 json);")

			configFile := GetConfigPath("end2end_test_kafka_key_value.yml")
			config := ParseConfigForTest(configFile)
			source := &config.Source
			TruncateTopic(source.Brokers, source.Topic, []int32{0})

			records := 1000
			messages := make([]string, records)
			keys := make([]string, records)
			for i := 0; i < records; i++ {
				if i%2 == 0 {
					keys[i] = fmt.Sprintf(`{"key_%v" : %v}`, i, i)
				} else {
					messages[i] = fmt.Sprintf(`{"value_%v" : %v}`, i, i)
				}
			}
			WriteToTopicWithKey(messages, keys, source.Brokers, source.Topic, 0, 0)
			_, err := Loader.KafkaLoaderEndEOF(configFile)
			Expect(err).To(BeNil())

			result := make([]int, 0)
			err = TestdbConn.Select(&result, "SELECT COUNT(*) FROM tbl_kafka_kv_json WHERE c1 IS NULL")
			Expect(err).To(BeNil())
			Expect(result[0]).To(Equal(records / 2))
			result = result[:0]
			err = TestdbConn.Select(&result, "SELECT COUNT(*) FROM tbl_kafka_kv_json WHERE c2 IS NULL")
			Expect(err).To(BeNil())
			Expect(result[0]).To(Equal(records / 2))
		})
		It("load key value json fail if both key and value are null", func() {
			testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS tbl_kafka_kv_json;")
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_kafka_kv_json(c1 json, c2 json);")

			configFile := GetConfigPath("end2end_test_kafka_key_value.yml")
			config := ParseConfigForTest(configFile)
			source := &config.Source
			TruncateTopic(source.Brokers, source.Topic, []int32{0})

			records := 10
			messages := make([]string, records)
			keys := make([]string, records)
			//keys and messages are empty strings
			WriteToTopicWithKey(messages, keys, source.Brokers, source.Topic, 0, 0)
			rep, err := Loader.KafkaLoaderEndEOF(configFile)
			Expect(err).NotTo(BeNil())
			Expect(rep).To(ContainSubstring("Zero length multi container data"))
		})

		It("load key value confluent avro successfully", func() {
			testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS tbl_kafka_kv_avro;")
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_kafka_kv_avro(c1 json, c2 json);")
			configFile := GetConfigPath("end2end_test_kafka_key_value_avro.yml")
			config := ParseConfigForTest(configFile)
			source := &config.Source
			TruncateTopic(source.Brokers, source.Topic, []int32{0})

			records := 1000
			schemaURL := "http://gpadmin:changeme@localhost:8081"
			keys := encodeAvroData(schema, records, schemaURL, true)
			values := encodeAvroData(schema, records, schemaURL, true)
			WriteToTopicWithKey(values, keys, source.Brokers, source.Topic, 0, 0)

			_, err := Loader.KafkaLoaderEndEOF(configFile)
			Expect(err).To(BeNil())
			result := make([]int, 0)
			err = TestdbConn.Select(&result, "SELECT COUNT(*) FROM tbl_kafka_kv_avro")
			Expect(err).To(BeNil())
			Expect(result[0]).To(Equal(records))
		})
		It("load key json value confluent avro successfully", func() {
			testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS tbl_kafka_key_json_value_avro;")
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_kafka_key_json_value_avro(c1 json, c2 json);")

			configFile := GetConfigPath("end2end_test_kafka_key_json_value_avro.yml")
			config := ParseConfigForTest(configFile)
			source := &config.Source
			TruncateTopic(source.Brokers, source.Topic, []int32{0})

			records := 3
			message := "{\n"
			message += "    \"a\": 1,\n"
			message += "    \"b\": \"abc\"\n"
			message += "}\n"
			url := "http://gpadmin:changeme@localhost:8081"
			values := encodeAvroData(schema, records, url, true)
			WriteToTopicWithKey(values, []string{message, message, message}, source.Brokers, source.Topic, 0, 0)

			_, err := Loader.KafkaLoaderEndEOF(configFile)
			Expect(err).To(BeNil())
			result := make([]int, 0)
			err = TestdbConn.Select(&result, "SELECT COUNT(*) FROM tbl_kafka_key_json_value_avro")
			Expect(err).To(BeNil())
			Expect(result[0]).To(Equal(records))
		})
		It("load key delimited value confluent avro successfully", func() {
			testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS tbl_kafka_key_delimited_value_avro;")
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_kafka_key_delimited_value_avro(c1 json, c2 int);")

			configFile := GetConfigPath("end2end_test_kafka_key_delimited_value_avro.yml")
			config := ParseConfigForTest(configFile)
			source := &config.Source
			TruncateTopic(source.Brokers, source.Topic, []int32{0})

			records := 3
			message := "2"
			url := "http://gpadmin:changeme@localhost:8081"
			values := encodeAvroData(schema, records, url, true)
			WriteToTopicWithKey(values, []string{message, message, message}, source.Brokers, source.Topic, 0, 0)

			_, err := Loader.KafkaLoaderEndEOF(configFile)
			Expect(err).To(BeNil())

			checkAvroShadow(TestdbConn)

			result := make([]int, 0)
			err = TestdbConn.Select(&result, "SELECT COUNT(*) FROM tbl_kafka_key_delimited_value_avro")
			Expect(err).To(BeNil())
			Expect(result[0]).To(Equal(records))
		})

		It("load different avro standalone schema for key and value", func() {
			testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS tbl_avro_ss_key_value;")
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_avro_ss_key_value(c1 json, c2 json);")

			configFile := GetConfigPath("end2end_avro_ss_key_and_value.yml")

			keySchema := `{
                "type": "record",
                "name": "TestRecord",
                "fields": [
                { "name": "id", "type": "int" }
                ]
            }`
			type key struct {
				Id int32
			}
			keys := make([]interface{}, 0)
			for i := 0; i < 3; i++ {
				keys = append(keys, &key{Id: int32(i)})
			}
			keyData, keySchemaPath := genAvroWithSchamaPath(keySchema, keys)

			valSchema := `{
                "type": "record",
                "name": "TestRecord",
                "fields": [
                { "name": "Name", "type": "string" }
                ]
            }`
			type value struct {
				Name string
			}
			vals := make([]interface{}, 0)
			for i := 0; i < 3; i++ {
				vals = append(vals, &value{Name: fmt.Sprintf("name%d", i)})
			}
			valData, valSchemaPath := genAvroWithSchamaPath(valSchema, vals)

			config := ParseConfigForTestWithProperties(configFile,
				map[string]string{
					"schema_path_key":   keySchemaPath,
					"schema_path_value": valSchemaPath,
				})
			source := &config.Source
			TruncateTopic(source.Brokers, source.Topic, []int32{0})
			WriteToTopicWithKey(
				[]string{valData[0].String(), valData[1].String(), valData[2].String()},
				[]string{keyData[0].String(), keyData[1].String(), keyData[2].String()},
				source.Brokers, source.Topic, 0, 0)

			msg, err := Loader.KafkaLoaderEndEOF(configFile, ConfigParams(
				fmt.Sprintf("schema_path_key=%s", keySchemaPath),
				fmt.Sprintf("schema_path_value=%s", valSchemaPath)))
			Expect(err).To(BeNil(), msg)
			var result []struct {
				C1      string
				C2      string
				checked bool
			}
			err = TestdbConn.Select(&result, "SELECT * FROM tbl_avro_ss_key_value ORDER BY c1->>'id'")
			Expect(err).To(BeNil())
			Expect(result).To(HaveLen(3))
			Expect(result[0].C1).To(Equal(`{"id": 0}`))
			Expect(result[0].C2).To(Equal(`{"Name": "name0"}`))
			Expect(result[1].C1).To(Equal(`{"id": 1}`))
			Expect(result[1].C2).To(Equal(`{"Name": "name1"}`))
			Expect(result[2].C1).To(Equal(`{"id": 2}`))
			Expect(result[2].C2).To(Equal(`{"Name": "name2"}`))
		})
	})
})
