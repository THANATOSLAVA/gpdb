package end2end

import (
	"fmt"
	"os/exec"
	"strings"

	"github.com/confluentinc/confluent-kafka-go/kafka"
	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/greenplum-db/gp-common-go-libs/testhelper"
	. "github.com/pivotal/gp-stream-server/kafkaload/common"
	"github.com/pivotal/gp-stream-server/utils/db"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
)

var _ = Describe("gpkafka schema test", func() {
	BeforeEach(func() {
		testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP TABLE IF EXISTS tbl_1_column_text;")
		testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP TABLE IF EXISTS gpkafka_tbl_1_column_text_b1dbe41a07afee9cdafd47018f70b783;")
		testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP SCHEMA IF EXISTS test_schema CASCADE;")
	})

	It("target table in user specified schema, staging schema is empty", func() {

		configFile := getConfigPath("end2end_schema_target.yml")
		config := ParseConfig(configFile)
		schema := config.Kafka.Output.Schema
		table := config.Kafka.Output.Table
		testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE SCHEMA "+schema)
		sql := fmt.Sprintf("CREATE TABLE %s(c1 TEXT);", db.GetQuotedSchemaTable(schema, table))
		testhelper.AssertQueryRuns(testdbConn.Connection(), sql)
		partitions := 1

		createTopic(config.Kafka.Input.Source.Topic, partitions)
		messages := []string{"aaa", "bbb", "ccc"}
		writeToTopic(messages, config.Kafka.Input.Source.Brokers,
			config.Kafka.Input.Source.Topic, 0, kafka.OffsetBeginning)
		output, err := kafkaLoaderEndEOF(configFile)
		gplog.Debug("output=%s", output)
		if err != nil {
			Fail(err.Error())
		}
		//check history table and target table exist in target schema
		tables, err := testdbConn.ListTable(schema)
		Expect(err).Should(BeNil())
		Expect(len(tables)).Should(Equal(2))
		//check external table exits in target schema
		cmd := exec.Command("psql", "-h", "localhost", "-U", "gpadmin", "testdb", "-c", fmt.Sprintf("\\dE %s.*", schema))
		extTables, err := cmd.CombinedOutput()
		Expect(err).Should(BeNil())
		Expect(strings.Contains(string(extTables), "gpkafkaloadext")).To(BeTrue())
		//check records inserted into gpdb
		result := make([]int, 0)
		testdbConn.Connection().Select(&result, fmt.Sprintf("SELECT count(*) from %s", db.GetQuotedSchemaTable(schema, table)))
		Expect(result[0]).To(Equal(3))

		//gpkafka check
		output, err = kafkaCheck(configFile, "all")
		if err != nil {
			Fail(err.Error())
		}
		output = getKafkaLoaderLog(output)
		gplog.Debug("check results \n %v", output)
		Expect(strings.Contains(output, "PartitionID\tStartTime\tEndTime\tBeginOffset\tEndOffset")).To(BeTrue())
		lines := strings.Split(output, "\n")

		// remove empty lines
		for {
			l := len(lines)
			if lines[l-1] == "" {
				lines = lines[:l-1]
			} else {
				break
			}
		}

		Expect(len(lines) == partitions+1).To(BeTrue())

	})

	It("External table and history table are all in user specified metadata schema", func() {
		testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 TEXT);")
		configFile := getConfigPath("end2end_schema_staging.yml")
		config := ParseConfig(configFile)
		stagingSchema := config.Kafka.Metadata.Schema
		testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE SCHEMA "+stagingSchema)
		partitions := 1
		numLines := 350 // batch size is 200

		createTopic(config.Kafka.Input.Source.Topic, partitions)
		// send message to partition 0
		messages := make([]string, numLines)
		for j := 0; j < numLines; j++ {
			messages[j] = fmt.Sprintf("%s_part:%d_line:%d", "test string", 0, j)
		}
		writeToTopic(messages, config.Kafka.Input.Source.Brokers, config.Kafka.Input.Source.Topic, 0, kafka.OffsetBeginning)
		//load partition 0 messages into gpdb, 2 batches
		output, err := kafkaLoaderEndEOF(configFile)
		if err != nil {
			Fail(err.Error())
		}
		gplog.Debug("output=%s", output)

		//check history table exist in staging schema
		tables, err := testdbConn.ListTable(stagingSchema)
		Expect(err).Should(BeNil())
		Expect(len(tables)).Should(Equal(1))
		//check external table exits in staging schema
		cmd := exec.Command("psql", "-h", "localhost", "-U", "gpadmin", "testdb", "-c", fmt.Sprintf("\\dE %s.*", stagingSchema))
		extTables, err := cmd.CombinedOutput()
		Expect(err).Should(BeNil())
		Expect(strings.Contains(string(extTables), "gpkafkaloadext")).To(BeTrue())
		//check target table in public schema
		exist, _ := testdbConn.CheckTableExist(config.Kafka.Output.Schema, config.Kafka.Output.Table)
		Expect(exist).To(BeTrue())
		//check records inserted into gpdb
		result := make([]int, 0)
		testdbConn.Connection().Select(&result, "SELECT count(*) from tbl_1_column_text")
		Expect(result[0]).To(Equal(numLines))

		//gpkafka check
		output, err = kafkaCheck(configFile, "all")
		if err != nil {
			Fail(err.Error())
		}
		output = getKafkaLoaderLog(output)
		gplog.Debug("check results \n %v", output)
		Expect(strings.Contains(output, "PartitionID\tStartTime\tEndTime\tBeginOffset\tEndOffset")).To(BeTrue())
		lines := strings.Split(output, "\n")
		// remove empty lines
		for {
			l := len(lines)
			if lines[l-1] == "" {
				lines = lines[:l-1]
			} else {
				break
			}
		}

		Expect(len(lines) == partitions*2+1).To(BeTrue())
	})
})
