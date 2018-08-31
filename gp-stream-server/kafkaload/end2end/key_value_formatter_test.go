package end2end

import (
	"fmt"
	"math/rand"

	"github.com/greenplum-db/gp-common-go-libs/testhelper"
	"github.com/greenplum-db/gpss/kafkaload/common"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
)

func genRandomString() string {
	data := make([]byte, 16)
	rand.Read(data)
	return string(data)
}

var _ = Describe("gpkafka key value formatter end to end integration tests", func() {

	Describe("loading with only key", func() {
		It("load csv using key", func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_kafka_key_csv(c1 int, c2 text);")

			configFile := getConfigPath("end2end_test_kafka_key_csv.yml")
			config := common.ParseConfig(configFile)
			source := &config.Kafka.Input.Source
			createTopic(source.Topic, 1, source.Brokers)

			writeToTopicWithKey([]string{genRandomString()}, []string{"3,aaa"}, source.Brokers, source.Topic, 0, 0)
			kafkaLoaderEndEOF(configFile)

			result := []struct {
				C1 int
				C2 string
			}{}

			sql := "SELECT c1,c2 FROM tbl_kafka_key_csv"
			if err := testdbConn.Connection().Select(&result, sql); err != nil {
				Fail(fmt.Sprintf("Failed to execute SQL: %s. %v", sql, err))
			}
			Expect(len(result)).To(Equal(1))
			Expect(result[0].C1).To(Equal(3))
			Expect(result[0].C2).To(Equal("aaa"))
		})

		It("load delimited using key", func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_kafka_key_delimited(c1 int, c2 text);")

			configFile := getConfigPath("end2end_test_kafka_key_delimited.yml")
			config := common.ParseConfig(configFile)
			source := &config.Kafka.Input.Source
			createTopic(source.Topic, 1, source.Brokers)

			writeToTopicWithKey([]string{genRandomString()}, []string{`3|aaa`}, source.Brokers, source.Topic, 0, 0)
			kafkaLoaderEndEOF(configFile)

			result := []struct {
				C1 int
				C2 string
			}{}
			sql := "SELECT c1,c2 FROM tbl_kafka_key_delimited"
			if err := testdbConn.Connection().Select(&result, sql); err != nil {
				Fail(fmt.Sprintf("Failed to execute SQL: %s. %v", sql, err))
			}
			Expect(len(result)).To(Equal(1))
			Expect(result[0].C1).To(Equal(3))
			Expect(result[0].C2).To(Equal("aaa"))
		})

		It("load json using key", func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_kafka_key_json(c1 json);")

			configFile := getConfigPath("end2end_test_kafka_key_json.yml")
			config := common.ParseConfig(configFile)
			source := &config.Kafka.Input.Source
			createTopic(source.Topic, 1, source.Brokers)

			json := `{"a":1}`
			writeToTopicWithKey([]string{genRandomString()}, []string{json}, source.Brokers, source.Topic, 0, 0)
			kafkaLoaderEndEOF(configFile)

			result := []struct {
				C1 string
			}{}
			sql := "SELECT c1 FROM tbl_kafka_key_json"
			if err := testdbConn.Connection().Select(&result, sql); err != nil {
				Fail(fmt.Sprintf("Failed to execute SQL: %s. %v", sql, err))
			}
			Expect(len(result)).To(Equal(1))
			Expect(result[0].C1).To(Equal(json))
		})
	})

	Describe("loading with only value", func() {
		It("load csv using value", func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_kafka_value_csv(c1 int, c2 text);")

			configFile := getConfigPath("end2end_test_kafka_value_csv.yml")
			config := common.ParseConfig(configFile)
			source := &config.Kafka.Input.Source
			createTopic(source.Topic, 1, source.Brokers)

			writeToTopic([]string{"3,aaa"}, source.Brokers, source.Topic, 0, 0)
			kafkaLoaderEndEOF(configFile)

			result := []struct {
				C1 int
				C2 string
			}{}

			sql := "SELECT c1,c2 FROM tbl_kafka_value_csv"
			if err := testdbConn.Connection().Select(&result, sql); err != nil {
				Fail(fmt.Sprintf("Failed to execute SQL: %s. %v", sql, err))
			}
			Expect(len(result)).To(Equal(1))
			Expect(result[0].C1).To(Equal(3))
			Expect(result[0].C2).To(Equal("aaa"))
		})

		It("load delimited using value", func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_kafka_value_delimited(c1 int, c2 text);")

			configFile := getConfigPath("end2end_test_kafka_value_delimited.yml")
			config := common.ParseConfig(configFile)
			source := &config.Kafka.Input.Source
			createTopic(source.Topic, 1, source.Brokers)

			writeToTopic([]string{`3|aaa`}, source.Brokers, source.Topic, 0, 0)
			kafkaLoaderEndEOF(configFile)

			result := []struct {
				C1 int
				C2 string
			}{}

			sql := "SELECT c1,c2 FROM tbl_kafka_value_delimited"
			if err := testdbConn.Connection().Select(&result, sql); err != nil {
				Fail(fmt.Sprintf("Failed to execute SQL: %s. %v", sql, err))
			}
			Expect(len(result)).To(Equal(1))
			Expect(result[0].C1).To(Equal(3))
			Expect(result[0].C2).To(Equal("aaa"))
		})

		It("load json using value", func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_kafka_value_json(c1 json);")

			configFile := getConfigPath("end2end_test_kafka_value_json.yml")
			config := common.ParseConfig(configFile)
			source := &config.Kafka.Input.Source
			createTopic(source.Topic, 1, source.Brokers)

			json := `{"a":1}`
			writeToTopic([]string{json}, source.Brokers, source.Topic, 0, 0)
			kafkaLoaderEndEOF(configFile)

			result := []struct {
				C1 string
			}{}
			sql := "SELECT c1 FROM tbl_kafka_value_json"
			if err := testdbConn.Connection().Select(&result, sql); err != nil {
				Fail(fmt.Sprintf("Failed to execute SQL: %s. %v", sql, err))
			}
			Expect(len(result)).To(Equal(1))
			Expect(result[0].C1).To(Equal(json))
		})
	})

	Describe("loading with both key and value", func() {
		It("load key value json successfully", func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_kafka_kv_json(c1 json, c2 json);")

			configFile := getConfigPath("end2end_test_kafka_key_value.yml")
			config := common.ParseConfig(configFile)
			source := &config.Kafka.Input.Source
			createTopic(source.Topic, 1, source.Brokers)

			records := 1000
			messages := make([]string, records)
			keys := make([]string, records)
			for i := 0; i < records; i++ {
				keys[i] = fmt.Sprintf(`{"key_%v" : %v}`, i, i)
				messages[i] = fmt.Sprintf(`{"value_%v" : %v}`, i, i)
			}
			writeToTopicWithKey(messages, keys, source.Brokers, source.Topic, 0, 0)
			kafkaLoaderEndEOF(configFile)
			result := make([]int, 0)
			testdbConn.Select(&result, "SELECT COUNT(*) FROM tbl_kafka_kv_json")
			Expect(result[0]).To(Equal(records))
		})

		It("load key value confluent avro successfully", func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_kafka_kv_avro(c1 json, c2 json);")

			configFile := getConfigPath("end2end_test_kafka_key_value_avro.yml")
			config := common.ParseConfig(configFile)
			source := &config.Kafka.Input.Source
			createTopic(source.Topic, 1, source.Brokers)

			input := config.Kafka.Input
			option := input.Option.KeyValueOption
			records := 1000
			keys := encodeAvroData(schema, records, option.KeyOption.AvroOption.SchemaURL)
			values := encodeAvroData(schema, records, option.ValueOption.AvroOption.SchemaURL)
			writeToTopicWithKey(values, keys, input.Source.Brokers, input.Source.Topic, 0, 0)

			kafkaLoaderEndEOF(configFile)
			result := make([]int, 0)
			testdbConn.Select(&result, "SELECT COUNT(*) FROM tbl_kafka_kv_avro")
			Expect(result[0]).To(Equal(records))
		})
	})
})
