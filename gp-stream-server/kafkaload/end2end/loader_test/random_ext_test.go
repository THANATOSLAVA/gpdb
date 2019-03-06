package load

import (
	"fmt"
	"strings"
	"time"

	"github.com/confluentinc/confluent-kafka-go/kafka"
	"github.com/greenplum-db/gp-common-go-libs/testhelper"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	. "github.com/pivotal/gp-stream-server/common/kafkaconfig"
	. "github.com/pivotal/gp-stream-server/kafkaload/end2end/test_utils"
)

var _ = Describe("kafkloader end to end integration tests", func() {
	Describe("random external table tests", func() {
		BeforeEach(func() {
			DropHistoryTables(TestdbConn.Connection())
			DropExternalTables(TestdbConn.Connection())
		})

		It("load two topic into same table, using random external table", func() {
			testhelper.AssertQueryRuns(TestdbConn.Connection(), "DROP TABLE IF EXISTS tbl_1_column_text;")
			testhelper.AssertQueryRuns(TestdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 TEXT);")
			messages := make([]string, 1000)
			for i := 0; i < len(messages); i++ {
				messages[i] = fmt.Sprintf("test message %d", i)
			}

			configFile := GetConfigPath("simple_correct.yml")
			config := ParseConfig(configFile)
			source := &config.Kafka.Input.Source
			TruncateTopic(source.Brokers, source.Topic, []int32{0})
			WriteToTopic(messages, source.Brokers, source.Topic, 0, kafka.OffsetBeginning)

			loader1 := Loader.KafkaLoader(configFile, RandomExternalTable())
			configFile = GetConfigPath("simple_correct_2_parts.yml")
			config = ParseConfig(configFile)
			source = &config.Kafka.Input.Source
			TruncateTopic(source.Brokers, source.Topic, []int32{0, 1})
			WriteToTopic(messages, source.Brokers, source.Topic, 0, kafka.OffsetBeginning)
			WriteToTopic(messages, source.Brokers, source.Topic, 1, kafka.OffsetBeginning)
			loader2 := Loader.KafkaLoader(configFile, RandomExternalTable())

			Expect(GetExternalTableCount("public")).To(Equal(2))
			time.Sleep(3 * time.Second)
			loader1.Wait()
			loader2.Wait()
			Expect(GetExternalTableCount("public")).To(Equal(0))
			result := make([]int, 0)
			TestdbConn.Connection().Select(&result, fmt.Sprintf("SELECT count(*) from tbl_1_column_text"))
			Expect(result[0]).To(Equal(len(messages) * 3))
		})

		It("external table should be cleaned if job fails", func() {
			testhelper.AssertQueryRuns(TestdbConn.Connection(), "DROP TABLE IF EXISTS tbl_1_column_int;")
			testhelper.AssertQueryRuns(TestdbConn.Connection(), "CREATE TABLE tbl_1_column_int(c1 int);")
			messages := make([]string, 1000)
			for i := 0; i < len(messages); i++ {
				messages[i] = fmt.Sprintf("test message %d", i)
			}

			configFile := GetConfigPath("simple_correct_int.yml")
			config := ParseConfig(configFile)
			KafkaWriteMessages(messages, config)
			output, _ := Loader.KafkaLoaderEndEOF(configFile, RandomExternalTable())
			Expect(GetExternalTableCount("public")).To(Equal(0))
			Expect(strings.ToLower(output)).To(ContainSubstring(`segment reject limit reached`))
		})
	})
})
