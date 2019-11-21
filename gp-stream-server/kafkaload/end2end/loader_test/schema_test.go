package load

import (
	"fmt"
	"os/exec"
	"strings"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/confluent-kafka-go/kafka"
	. "github.com/pivotal/gp-stream-server/kafkaload/end2end/test_utils"
	"github.com/pivotal/gp-stream-server/utils/db"
	"github.com/pivotal/gp-stream-server/utils/testhelper"
)

var _ = Describe("gpkafka schema test", func() {
	BeforeEach(func() {
		testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS tbl_1_column_text;")
		DropHistoryTables(TestdbConn)
		testhelper.AssertQueryRuns(TestdbConn, "DROP SCHEMA IF EXISTS test_schema CASCADE;")
	})

	It("target table in user specified schema, staging schema is empty", func() {

		configFile := GetConfigPath("end2end_schema_target.yml")
		config := ParseConfigForTest(configFile)
		schema := config.Kafka.Output.Schema
		table := config.Kafka.Output.Table
		testhelper.AssertQueryRuns(TestdbConn, "CREATE SCHEMA "+schema)
		sql := fmt.Sprintf("CREATE TABLE %s(c1 TEXT);", db.GetQuotedSchemaTable(schema, table))
		testhelper.AssertQueryRuns(TestdbConn, sql)
		//partitions := 1

		source := &config.Kafka.Input.Source
		TruncateTopic(source.Brokers, source.Topic, []int32{0})
		messages := []string{"aaa", "bbb", "ccc"}
		WriteToTopic(messages, source.Brokers, source.Topic, 0, kafka.OffsetBeginning)
		output, _ := Loader.KafkaLoaderEndEOF(configFile)
		gplog.Debug("output=%s", output)

		//check history table and target table exist in target schema
		tables, err := TestdbConn.ListTable(schema)
		Expect(err).Should(BeNil())
		Expect(len(tables)).Should(Equal(2))
		//check external table exits in target schema
		cmd := exec.Command("psql", "-h", "localhost", "-U", "gpadmin", "testdb", "-c", fmt.Sprintf("\\dE %s.*", schema))
		extTables, err := cmd.CombinedOutput()
		Expect(err).Should(BeNil())
		Expect(strings.Contains(string(extTables), "gpkafkaloadext")).To(BeTrue())
		//check records inserted into gpdb
		result := make([]int, 0)
		TestdbConn.Select(&result, fmt.Sprintf("SELECT count(*) from %s", db.GetQuotedSchemaTable(schema, table)))
		Expect(result[0]).To(Equal(3))

		//TODO: kafka check to verify batches info
		//gpkafka check
		//	output, err = kafkaCheck(configFile, "all")
		//	if err != nil {
		//		Fail(err.Error())
		//	}
		//	output = getKafkaLoaderLog(output)
		//	gplog.Debug("check results \n %v", output)
		//	Expect(strings.Contains(output, "PartitionID\tStartTime\tEndTime\tBeginOffset\tEndOffset")).To(BeTrue())
		//	lines := strings.Split(output, "\n")

		//	// remove empty lines
		//	for {
		//		l := len(lines)
		//		if lines[l-1] == "" {
		//			lines = lines[:l-1]
		//		} else {
		//			break
		//		}
		//	}

		//	Expect(len(lines) == partitions+1).To(BeTrue())

	})

	It("External table and history table are all in user specified metadata schema", func() {
		testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_1_column_text(c1 TEXT);")
		configFile := GetConfigPath("end2end_schema_staging.yml")
		config := ParseConfigForTest(configFile)
		stagingSchema := config.Kafka.Metadata.Schema
		testhelper.AssertQueryRuns(TestdbConn, "CREATE SCHEMA "+stagingSchema)
		//partitions := 1
		numLines := 350 // batch size is 200

		source := &config.Kafka.Input.Source
		TruncateTopic(source.Brokers, source.Topic, []int32{0})
		// send message to partition 0
		messages := make([]string, numLines)
		for j := 0; j < numLines; j++ {
			messages[j] = fmt.Sprintf("%s_part:%d_line:%d", "test string", 0, j)
		}
		WriteToTopic(messages, source.Brokers, source.Topic, 0, kafka.OffsetBeginning)
		//load partition 0 messages into gpdb, 2 batches
		output, _ := Loader.KafkaLoaderEndEOF(configFile)
		gplog.Debug("output=%s", output)

		//check history table exist in staging schema
		tables, err := TestdbConn.ListTable(stagingSchema)
		Expect(err).Should(BeNil())
		Expect(len(tables)).Should(Equal(1))
		//check external table exits in staging schema
		cmd := exec.Command("psql", "-h", "localhost", "-U", "gpadmin", "testdb", "-c", fmt.Sprintf("\\dE %s.*", stagingSchema))
		extTables, err := cmd.CombinedOutput()
		Expect(err).Should(BeNil())
		Expect(strings.Contains(string(extTables), "gpkafkaloadext")).To(BeTrue())
		//check target table in public schema
		exist, _ := TestdbConn.CheckTableExist(config.Kafka.Output.Schema, config.Kafka.Output.Table)
		Expect(exist).To(BeTrue())
		//check records inserted into gpdb
		result := make([]int, 0)
		TestdbConn.Select(&result, "SELECT count(*) from tbl_1_column_text")
		Expect(result[0]).To(Equal(numLines))
	})

	It("target table in user specified mixed-case schema, staging schema is empty", func() {
		configFile := GetConfigPath("end2end_schema_target_mixed_case.yml")
		config := ParseConfigForTest(configFile)
		schema := config.Kafka.Output.Schema
		table := config.Kafka.Output.Table
		testhelper.AssertQueryRuns(TestdbConn, fmt.Sprintf(`CREATE SCHEMA "%s"`, schema))
		sql := fmt.Sprintf("CREATE TABLE %s(c1 TEXT);", db.GetQuotedSchemaTable(schema, table))
		testhelper.AssertQueryRuns(TestdbConn, sql)

		source := &config.Kafka.Input.Source
		TruncateTopic(source.Brokers, source.Topic, []int32{0})
		messages := []string{"aaa", "bbb", "ccc"}
		WriteToTopic(messages, source.Brokers, source.Topic, 0, kafka.OffsetBeginning)
		output, _ := Loader.KafkaLoaderEndEOF(configFile)
		gplog.Debug("output=%s", output)

		//check history table and target table exist in target schema
		tables, err := TestdbConn.ListTable(schema)
		Expect(err).Should(BeNil())
		Expect(len(tables)).Should(Equal(2))
		//check external table exits in target schema
		cmd := exec.Command("psql", "-h", "localhost", "-U", "gpadmin", "testdb", "-c", fmt.Sprintf(`\dE "%s".*`, schema))
		extTables, err := cmd.CombinedOutput()
		Expect(err).Should(BeNil())
		Expect(strings.Contains(string(extTables), "gpkafkaloadext")).To(BeTrue())
		//check records inserted into gpdb
		result := make([]int, 0)
		TestdbConn.Select(&result, fmt.Sprintf("SELECT count(*) from %s", db.GetQuotedSchemaTable(schema, table)))
		Expect(result[0]).To(Equal(3))
	})
})
