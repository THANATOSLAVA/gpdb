package end2end

import (
	"fmt"

	gpss "github.com/pivotal/gp-stream-server"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	. "github.com/pivotal/gp-stream-server/kafkaload/end2end/test_utils"
	"github.com/pivotal/gp-stream-server/utils/testhelper"
)

var _ = Describe("gpkafka load gpss_jsonb type test", func() {
	BeforeEach(func() {
		ver, err := TestdbConn.GetGPDBVersion()
		Expect(err).To(Succeed())
		if ver.Major != 6 {
			// jsonb was introduced by gpdb6
			Skip(fmt.Sprintf("Skip jsonb tests for GPDB %v", ver))
		}
		DropHistoryTables(TestdbConn)
	})

	It("Json data contains \\u0000, targe column type is json", func() {
		testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS gp_jsonb_test;")
		testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE gp_jsonb_test(j json);")
		tableName := "gp_jsonb_test"
		message := `{"a": "\u0000", "b": 2}`
		configFile := GetConfigPath("gp_jsonb_cast_json.yml")
		config := ParseConfigForTest(configFile)

		source := &config.Source
		TruncateTopic(source.Brokers, source.Topic, []int32{0})
		WriteToTopic([]string{message}, source.Brokers, source.Topic, 0, 0)

		output, err := Loader.KafkaLoaderEndEOF(configFile)
		gpss.Glogger.Debugf("kafka load output: %v", output)
		gpss.Glogger.Debugf("kafka load error: %v", err)
		Expect(err).To(BeNil())

		result := make([]struct {
			J string
		}, 0)
		err = TestdbConn.Select(&result, fmt.Sprintf("SELECT * FROM %s;", tableName))
		Expect(err).To(BeNil())
		Expect(result[0].J).To(ContainSubstring(`{"a": "\\u0000", "b": 2}`))
	})

	It("Json data contains \\ude04, orphan low surrogate, targe column type is jsonb", func() {
		testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS gp_jsonb_test;")
		testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE gp_jsonb_test(j jsonb);")
		//use the same table name and config file as the last case, but column type is jsonb
		tableName := "gp_jsonb_test"
		message := `{"a": "\ude04", "b": 2}`
		configFile := GetConfigPath("gp_jsonb_cast_json.yml")
		config := ParseConfigForTest(configFile)

		source := &config.Source
		TruncateTopic(source.Brokers, source.Topic, []int32{0})
		WriteToTopic([]string{message}, source.Brokers, source.Topic, 0, 0)

		output, err := Loader.KafkaLoaderEndEOF(configFile)
		gpss.Glogger.Debugf("kafka load output: %v", output)
		gpss.Glogger.Debugf("kafka load error: %v", err)
		Expect(err).To(BeNil())

		result := make([]struct {
			J string
		}, 0)
		err = TestdbConn.Select(&result, fmt.Sprintf("SELECT * FROM %s;", tableName))
		Expect(err).To(BeNil())
		Expect(result[0].J).To(ContainSubstring(`{"a": "\\ude04", "b": 2}`))
	})

	It("Use gpss_jsonb expression", func() {
		testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS gp_jsonb_test;")
		testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE gp_jsonb_test(c1 text)")
		tableName := "gp_jsonb_test"
		message1 := `{"a": "\u0000", "b": 2}`
		message2 := `{"a": "\u0001", "b": 2}`
		message3 := `{"a": "\ude04", "b": 2}`
		// incomplete Unicode escape, will report error
		message4 := `{"a": "\u000g", "b": 2}`
		// error_limit is 2
		configFile := GetConfigPath("gp_jsonb_expression.yml")
		config := ParseConfigForTest(configFile)

		source := &config.Source
		TruncateTopic(source.Brokers, source.Topic, []int32{0})
		WriteToTopic([]string{message1, message2, message3, message4}, source.Brokers, source.Topic, 0, 0)

		output, err := Loader.KafkaLoaderEndEOF(configFile)
		gpss.Glogger.Debugf("kafka load output: %v", output)
		gpss.Glogger.Debugf("kafka load error: %v", err)
		Expect(err).To(BeNil())

		result := make([]int, 0)
		err = TestdbConn.Select(&result, fmt.Sprintf("SELECT count(*) FROM %s;", tableName))
		Expect(err).To(BeNil())
		Expect(result[0]).To(Equal(3))
	})

	It("Cast json to gp_jsonb in expression", func() {
		testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS gp_jsonb_test;")
		testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE gp_jsonb_test(c1 text)")
		tableName := "gp_jsonb_test"
		message1 := `{"a": "\u0000", "b": 2}`
		message2 := `{"a": "\u0001", "b": 2}`
		message3 := `{"a": "\ude04", "b": 2}`
		configFile := GetConfigPath("gp_jsonb_castfrom_json.yml")
		config := ParseConfigForTest(configFile)

		source := &config.Source
		TruncateTopic(source.Brokers, source.Topic, []int32{0})
		WriteToTopic([]string{message1, message2, message3}, source.Brokers, source.Topic, 0, 0)

		output, err := Loader.KafkaLoaderEndEOF(configFile)
		gpss.Glogger.Debugf("kafka load output: %v", output)
		gpss.Glogger.Debugf("kafka load error: %v", err)
		Expect(err).To(BeNil())

		result := make([]int, 0)
		err = TestdbConn.Select(&result, fmt.Sprintf("SELECT count(*) FROM %s;", tableName))
		Expect(err).To(BeNil())
		Expect(result[0]).To(Equal(3))
	})

	It("Sytax error in json text, target column is json", func() {
		testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS gp_jsonb_test;")
		testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE gp_jsonb_test(j json)")
		tableName := "gp_jsonb_test"
		// quotes not closed
		message1 := `{"a": "x}`
		// contains new line
		message2 := `{"a": "xx
		123": 2}`
		message3 := `{"a": "\u00g"}`
		configFile := GetConfigPath("gp_jsonb_cast_json.yml")
		config := ParseConfigForTest(configFile)
		source := &config.Source
		TruncateTopic(source.Brokers, source.Topic, []int32{0})
		WriteToTopic([]string{message1, message2, message3}, source.Brokers, source.Topic, 0, 0)

		output, err := Loader.KafkaLoaderEndEOF(configFile)
		gpss.Glogger.Debugf("kafka load output: %v", output)
		gpss.Glogger.Debugf("kafka load error: %v", err)
		//error_limit is 3
		Expect(err).NotTo(BeNil())
		Expect(string(output)).To(ContainSubstring(`segment reject limit reached, aborting operation`))

		result := make([]int, 0)
		err = TestdbConn.Select(&result, fmt.Sprintf("SELECT count(*) FROM %s;", tableName))
		Expect(err).To(BeNil())
		Expect(result[0]).To(Equal(0))
	})

	It("Load avro messages and cast to gp_jsonb", func() {

		testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS gp_jsonb_test;")
		testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE gp_jsonb_test(c1 json);")

		tableName := "gp_jsonb_test"
		records := 100
		data, _ := generateAvroData(records, false)
		data = data[8:] // skip 8 bytes header as it will be added by gpkafka
		configFile := GetConfigPath("gp_jsonb_avro.yml")
		config := ParseConfigForTest(configFile)

		source := &config.Source
		TruncateTopic(source.Brokers, source.Topic, []int32{0})
		WriteToTopic([]string{string(data)}, source.Brokers,
			source.Topic, 0, 0)

		output, _ := Loader.KafkaLoaderEndEOF(configFile)
		gpss.Glogger.Debugf("kafka load output: %v", output)

		result := make([]int, 0)
		err := TestdbConn.Select(&result, fmt.Sprintf("SELECT count(*) FROM %s;", tableName))
		Expect(err).To(BeNil())
		Expect(result[0]).To(Equal(records))
	})
})
