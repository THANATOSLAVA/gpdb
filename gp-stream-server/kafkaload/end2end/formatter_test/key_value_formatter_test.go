package end2end

import (
	"fmt"
	"math/rand"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	. "github.com/pivotal/gp-stream-server/kafkaload/end2end/test_utils"
	"github.com/pivotal/gp-stream-server/utils/testhelper"
)

func genRandomString() string {
	data := make([]byte, 16)
	rand.Read(data)
	return string(data)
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
			source := &config.Kafka.Input.Source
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
			source := &config.Kafka.Input.Source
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

		It("load json using key", func() {
			testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS tbl_kafka_key_json;")
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_kafka_key_json(c1 json);")

			configFile := GetConfigPath("end2end_test_kafka_key_json.yml")
			config := ParseConfigForTest(configFile)
			source := &config.Kafka.Input.Source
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
			source := &config.Kafka.Input.Source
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
			source := &config.Kafka.Input.Source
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

		It("load json using value", func() {
			testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS tbl_kafka_value_json;")
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_kafka_value_json(c1 json);")

			configFile := GetConfigPath("end2end_test_kafka_value_json.yml")
			config := ParseConfigForTest(configFile)
			source := &config.Kafka.Input.Source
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
			source := &config.Kafka.Input.Source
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
			source := &config.Kafka.Input.Source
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
			source := &config.Kafka.Input.Source
			TruncateTopic(source.Brokers, source.Topic, []int32{0})

			records := 10
			messages := make([]string, records)
			keys := make([]string, records)
			//keys and messages are empty strings
			WriteToTopicWithKey(messages, keys, source.Brokers, source.Topic, 0, 0)
			rep, err := Loader.KafkaLoaderEndEOF(configFile)
			Expect(err).NotTo(BeNil())
			Expect(rep).To(ContainSubstring("Zero length kafka kay value data"))
		})

		It("load key value confluent avro successfully", func() {
			testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS tbl_kafka_kv_avro;")
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_kafka_kv_avro(c1 json, c2 json);")
			configFile := GetConfigPath("end2end_test_kafka_key_value_avro.yml")
			config := ParseConfigForTest(configFile)
			source := &config.Kafka.Input.Source
			TruncateTopic(source.Brokers, source.Topic, []int32{0})

			input := config.Kafka.Input
			records := 1000
			schemaURL := "http://localhost:8081"
			keys := encodeAvroData(schema, records, schemaURL)
			values := encodeAvroData(schema, records, schemaURL)
			WriteToTopicWithKey(values, keys, input.Source.Brokers, input.Source.Topic, 0, 0)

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
			source := &config.Kafka.Input.Source
			TruncateTopic(source.Brokers, source.Topic, []int32{0})

			input := config.Kafka.Input
			option := input.Option.KeyValueOption
			records := 3
			message := "{\n"
			message += "    \"a\": 1,\n"
			message += "    \"b\": \"abc\"\n"
			message += "}\n"
			values := encodeAvroData(schema, records, option.ValueOption.AvroOption.SchemaURL)
			WriteToTopicWithKey(values, []string{message, message, message}, input.Source.Brokers, input.Source.Topic, 0, 0)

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
			source := &config.Kafka.Input.Source
			TruncateTopic(source.Brokers, source.Topic, []int32{0})

			input := config.Kafka.Input
			option := input.Option.KeyValueOption
			records := 3
			message := "2"
			values := encodeAvroData(schema, records, option.ValueOption.AvroOption.SchemaURL)
			WriteToTopicWithKey(values, []string{message, message, message}, input.Source.Brokers, input.Source.Topic, 0, 0)

			_, err := Loader.KafkaLoaderEndEOF(configFile)
			Expect(err).To(BeNil())
			result := make([]int, 0)
			err = TestdbConn.Select(&result, "SELECT COUNT(*) FROM tbl_kafka_key_delimited_value_avro")
			Expect(err).To(BeNil())
			Expect(result[0]).To(Equal(records))
		})
	})
})
