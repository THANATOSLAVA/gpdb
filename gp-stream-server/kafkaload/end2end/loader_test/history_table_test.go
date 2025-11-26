package load

import (
	"fmt"
	"strings"
	"time"

	"github.com/confluentinc/confluent-kafka-go/kafka"
	"github.com/pivotal/gp-stream-server/cmd/cli"
	. "github.com/pivotal/gp-stream-server/kafkaload/end2end/test_utils"
	"github.com/pivotal/gp-stream-server/utils/db"
	"github.com/pivotal/gp-stream-server/utils/testhelper"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
)

func createSchema(schema string) {
	testhelper.AssertQueryRuns(TestdbConn, fmt.Sprintf("DROP SCHEMA IF EXISTS %v CASCADE;", schema))
	testhelper.AssertQueryRuns(TestdbConn, fmt.Sprintf("CREATE SCHEMA %v;", schema))
}

var _ = Describe("kafka loader end_to_end verify history table", func() {

	BeforeEach(func() {
		testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS tbl_1_column_text;")
		DropHistoryTables(TestdbConn)
		TruncateTopic("127.0.0.1:9092", "test1", []int32{0})
		TruncateTopic("127.0.0.1:9092", "test3", []int32{0, 1, 2})
	})

	It("create a topic of 3 partitions, write data to all 3 partitions, history table records correct offsets", func() {
		numPartitions := 3
		//lines per partition
		numLines := 1001
		testString := "test string"

		testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_1_column_text(c1 TEXT);")

		configFile := GetConfigPath("end2end_test_multi_partitions.yml")
		config := ParseConfigForTest(configFile)

		for i := 0; i < numPartitions; i++ {
			messages := make([]string, numLines)
			for j := 0; j < numLines; j++ {
				messages[j] = fmt.Sprintf("%s_part:%d_line:%d", testString, i, j)
			}
			WriteToTopic(messages, config.Source.Brokers, config.Source.Topic, int32(i), kafka.OffsetBeginning)
		}
		_, err := Loader.KafkaLoaderEndEOF(configFile)
		Expect(err).Should(BeNil())

		var sql string
		result := make([]int, 0)
		beginOffset := make([]int, 0)
		htp := config.NewDefaultHistoryTableProvider()
		historyTable := htp.GetHistoryTable()
		for i := 0; i < numPartitions; i++ {
			sql = fmt.Sprintf("select max(endoffset) from %s where partitionid = %d", historyTable, i)
			Expect(TestdbConn.Select(&result, sql)).Should(Succeed())
			sql = fmt.Sprintf("select min(beginoffset) from %s where partitionid = %d", historyTable, i)
			Expect(TestdbConn.Select(&beginOffset, sql)).Should(Succeed())
			Expect(result[0] - beginOffset[0]).To(Equal(numLines))
			result = make([]int, 0)
			beginOffset = make([]int, 0)
		}
	})

	It("create a topic of 3 partitions, write data to 2 of the 3 partitions, history table can record correct offsets", func() {
		numPartitions := 3
		writePartitions := 2
		//lines per partition
		numLines := 1001
		testString := "test string"

		testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_1_column_text(c1 TEXT);")

		configFile := GetConfigPath("end2end_test_multi_partitions.yml")
		config := ParseConfigForTest(configFile)

		for i := 0; i < writePartitions; i++ {
			messages := make([]string, numLines)
			for j := 0; j < numLines; j++ {
				messages[j] = fmt.Sprintf("%s_part:%d_line:%d", testString, i, j)
			}
			WriteToTopic(messages, config.Source.Brokers, config.Source.Topic, int32(i), kafka.OffsetBeginning)
		}
		_, err := Loader.KafkaLoaderEndEOF(configFile)
		Expect(err).Should(BeNil())

		var sql string
		result := make([]int, 0)
		beginOffset := make([]int, 0)
		htp := config.NewDefaultHistoryTableProvider()
		historyTable := htp.GetHistoryTable()

		for i := 0; i < writePartitions; i++ {
			sql = fmt.Sprintf("select max(endoffset) from %s where partitionid = %d", historyTable, i)
			Expect(TestdbConn.Select(&result, sql)).Should(Succeed())
			sql = fmt.Sprintf("select min(beginoffset) from %s where partitionid = %d", historyTable, i)
			Expect(TestdbConn.Select(&beginOffset, sql)).Should(Succeed())
			Expect(result[0] - beginOffset[0]).To(Equal(numLines))
			result = make([]int, 0)
			beginOffset = make([]int, 0)
		}
		for i := writePartitions; i < numPartitions; i++ {
			sql = fmt.Sprintf("select max(endoffset) from %s where partitionid = %d", historyTable, i)
			Expect(TestdbConn.Select(&result, sql)).Should(Succeed())
			sql = fmt.Sprintf("select min(beginoffset) from %s where partitionid = %d", historyTable, i)
			Expect(TestdbConn.Select(&beginOffset, sql)).Should(Succeed())
			Expect(result[0] - beginOffset[0]).To(Equal(int(0)))
			result = make([]int, 0)
		}
	})

	It("migrate from 1.3.0 history table, meta schema is same as output schema", func() {
		testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_1_column_text(c1 TEXT);")
		configFile := GetConfigPath("simple_correct.yml")
		config := ParseConfigForTest(configFile)
		v130Provider := config.NewV130HistoryTableProvider()
		defaultProvider := config.NewDefaultHistoryTableProvider()
		v130Table := v130Provider.GetHistoryTable()
		defaultTable := defaultProvider.GetHistoryTable()

		Expect(v130Table).To(Equal(defaultTable))

		_, err := TestdbConn.CreateTable(v130Table, historyTableGpss130)
		Expect(err).To(BeNil())

		_, err = Loader.KafkaLoaderEndEOF(configFile)
		Expect(err).To(BeNil())

		ok, err := TestdbConn.CheckTableExist("public", v130Table)
		Expect(err).To(BeNil())
		Expect(ok).To(BeTrue())
	})

	It("migrate from 1.3.0 history table, rename table", func() {
		configFile := GetConfigPath("end2end_test_meta_output_schema.yml")
		config := ParseConfigForTest(configFile)

		createSchema(config.Metadata.Schema)
		createSchema(config.Output.Schema)
		testhelper.AssertQueryRuns(TestdbConn, fmt.Sprintf("DROP TABLE IF EXISTS %v.tbl_1_column_text;", config.Output.Schema))
		testhelper.AssertQueryRuns(TestdbConn, fmt.Sprintf("CREATE TABLE %v.tbl_1_column_text(c1 TEXT);", config.Output.Schema))

		v130Provider := config.NewV130HistoryTableProvider()
		defaultProvider := config.NewDefaultHistoryTableProvider()
		v130Table := v130Provider.GetHistoryTable()
		defaultTable := defaultProvider.GetHistoryTable()

		Expect(v130Table).ToNot(Equal(defaultTable))

		_, err := TestdbConn.CreateTable(db.GetQuotedSchemaTable(config.Metadata.Schema, v130Table), historyTableGpss130)
		Expect(err).To(Succeed())
		_, err = Loader.KafkaLoaderEndEOF(configFile)
		Expect(err).To(BeNil())

		ok, err := TestdbConn.CheckTableExist(config.Metadata.Schema, v130Table)
		Expect(err).To(BeNil())
		Expect(ok).To(BeFalse())

		ok, err = TestdbConn.CheckTableExist(config.Metadata.Schema, defaultTable)
		Expect(err).To(BeNil())
		Expect(ok).To(BeTrue())

	})

	It("migrate from 1.3.0 history table, merge table", func() {
		configFile := GetConfigPath("end2end_test_meta_output_schema.yml")
		config := ParseConfigForTest(configFile)

		createSchema(config.Metadata.Schema)
		createSchema(config.Output.Schema)
		testhelper.AssertQueryRuns(TestdbConn, fmt.Sprintf("DROP TABLE IF EXISTS %v.tbl_1_column_text;", config.Output.Schema))
		testhelper.AssertQueryRuns(TestdbConn, fmt.Sprintf("CREATE TABLE %v.tbl_1_column_text(c1 TEXT);", config.Output.Schema))

		v130Provider := config.NewV130HistoryTableProvider()
		defaultProvider := config.NewDefaultHistoryTableProvider()
		v131Provider := config.NewV126HistoryTableProvider()

		source := &config.Source

		// First load 100 messages using current gpss, this will
		// generate history record in 1.3.2 history table.
		messages := make([]string, 100)
		for i := range messages {
			messages[i] = "test message"
		}
		KafkaWriteMessages(messages, config)
		_, err := Loader.KafkaLoaderEndEOF(configFile)
		Expect(err).To(BeNil())

		fullTableName := func(tableName string) string {
			return db.GetQuotedSchemaTable(config.Metadata.Schema, tableName)
		}

		_, err = TestdbConn.CreateTable(fullTableName(v130Provider.GetHistoryTable()), historyTableGpss130)
		Expect(err).To(BeNil())
		// Insert a history record to 1.3.0 history table for 20
		// messages to simulate loading by gpss 1.3.0.
		start, err := TestdbConn.GetDBTime()
		Expect(err).To(BeNil())
		time.Sleep(time.Second)
		end, err := TestdbConn.GetDBTime()
		Expect(err).To(BeNil())
		beginOffset := GetPartitionOffset(source.Brokers, source.Topic, 0)
		endOffset := beginOffset + 20
		sql := fmt.Sprintf("INSERT INTO %s VALUES ('%s', '%s', %d, %d, %d, '%s', '%s')",
			fullTableName(v130Provider.GetHistoryTable()), start, end, beginOffset, endOffset, 0,
			source.Topic, "1.0")
		_, err = TestdbConn.Exec(sql)
		Expect(err).To(BeNil())

		ok, err := TestdbConn.CheckTableExist(config.Metadata.Schema, defaultProvider.GetHistoryTable())
		Expect(err).To(BeNil())
		Expect(ok).To(BeTrue())

		//rename existed v132 history table name to be v131/v126 history table name, to make the migrateExistMetaAtV131/mergeHistoryRecord work
		err = TestdbConn.RenameTable(config.Metadata.Schema, defaultProvider.GetHistoryTable(), v131Provider.GetHistoryTable())
		Expect(err).To(BeNil())

		// Produce 100 messages, and load again. The 1.3.0 history table
		// should be renamed to deprecate, and continue from offset 120,
		// so only 180 messages loaded in total.
		KafkaWriteMessages(messages, config)
		_, err = Loader.KafkaLoaderEndEOF(configFile)
		Expect(err).To(BeNil())
		ok, err = TestdbConn.CheckTableExist(config.Metadata.Schema, v130Provider.GetHistoryTable())
		Expect(err).To(BeNil())
		Expect(ok).To(BeFalse())
		ok, err = TestdbConn.CheckTableExist(config.Metadata.Schema, v130Provider.GetDeprecatedHistoryTable())
		Expect(err).To(BeNil())
		Expect(ok).To(BeTrue())
		ok, err = TestdbConn.CheckTableExist(config.Metadata.Schema, defaultProvider.GetHistoryTable())
		Expect(err).To(BeNil())
		Expect(ok).To(BeTrue())
		var count []int
		err = TestdbConn.Select(&count, fmt.Sprintf("SELECT COUNT(*) FROM %v.tbl_1_column_text", config.Output.Schema))
		Expect(err).To(BeNil())
		Expect(len(count)).To(Equal(1))
		Expect(count[0]).To(Equal(180))
	})

	It("output schema change, should load data from beginning when failed to find the history table", func() {
		configFile := GetConfigPath("end2end_test_meta_output_schema.yml")
		config := ParseConfigForTest(configFile)

		createSchema(config.Metadata.Schema)
		createSchema(config.Output.Schema)
		testhelper.AssertQueryRuns(TestdbConn, fmt.Sprintf("DROP TABLE IF EXISTS %v.tbl_1_column_text;", config.Output.Schema))
		testhelper.AssertQueryRuns(TestdbConn, fmt.Sprintf("CREATE TABLE %v.tbl_1_column_text(c1 TEXT);", config.Output.Schema))

		messages := make([]string, 100)
		for i := range messages {
			messages[i] = "test message"
		}
		KafkaWriteMessages(messages, config)
		_, err := Loader.KafkaLoaderEndEOF(configFile)
		Expect(err).To(BeNil())

		configFile1 := GetConfigPath("end2end_test_meta_output1_schema.yml")
		config1 := ParseConfigForTest(configFile1)

		testhelper.AssertQueryRuns(TestdbConn, fmt.Sprintf("ALTER SCHEMA %v RENAME TO %v;", config.Output.Schema, config1.Output.Schema))

		_, err = Loader.KafkaLoaderEndEOF(configFile1)
		Expect(err).To(BeNil())

		var count []int
		err = TestdbConn.Select(&count, fmt.Sprintf("SELECT COUNT(*) FROM %v.tbl_1_column_text", config1.Output.Schema))
		Expect(err).To(BeNil())
		Expect(len(count)).To(Equal(1))
		// Every message is loaded twice
		Expect(count[0]).To(Equal(len(messages) * 2))
	})

	It("metadata schema altered, old history table exists in new meta schema, should load data from history table", func() {
		configFile := GetConfigPath("end2end_test_meta_output_schema.yml")
		config := ParseConfigForTest(configFile)

		createSchema(config.Metadata.Schema)
		createSchema(config.Output.Schema)
		testhelper.AssertQueryRuns(TestdbConn, fmt.Sprintf("DROP TABLE IF EXISTS %v.tbl_1_column_text;", config.Output.Schema))
		testhelper.AssertQueryRuns(TestdbConn, fmt.Sprintf("CREATE TABLE %v.tbl_1_column_text(c1 TEXT);", config.Output.Schema))

		messages := make([]string, 100)
		for i := range messages {
			messages[i] = "test message"
		}
		KafkaWriteMessages(messages, config)
		_, err := Loader.KafkaLoaderEndEOF(configFile)
		Expect(err).To(BeNil())

		configFile2 := GetConfigPath("end2end_test_meta1_output_schema.yml")
		config2 := ParseConfigForTest(configFile2)

		testhelper.AssertQueryRuns(TestdbConn, fmt.Sprintf("ALTER SCHEMA %v RENAME TO %v;", config.Metadata.Schema, config2.Metadata.Schema))

		_, err = Loader.KafkaLoaderEndEOF(configFile2)
		Expect(err).To(BeNil())

		var count []int
		err = TestdbConn.Select(&count, fmt.Sprintf("SELECT COUNT(*) FROM %v.tbl_1_column_text", config2.Output.Schema))
		Expect(err).To(BeNil())
		Expect(len(count)).To(Equal(1))
		Expect(count[0]).To(Equal(len(messages)))
	})

	It("metadata schema changed, old history table doesn't exist in new meta schema, should load data from beginning", func() {
		configFile := GetConfigPath("end2end_test_meta_output_schema.yml")
		config := ParseConfigForTest(configFile)

		createSchema(config.Metadata.Schema)
		createSchema(config.Output.Schema)
		testhelper.AssertQueryRuns(TestdbConn, fmt.Sprintf("DROP TABLE IF EXISTS %v.tbl_1_column_text;", config.Output.Schema))
		testhelper.AssertQueryRuns(TestdbConn, fmt.Sprintf("CREATE TABLE %v.tbl_1_column_text(c1 TEXT);", config.Output.Schema))

		messages := make([]string, 100)
		for i := range messages {
			messages[i] = "test message"
		}
		KafkaWriteMessages(messages, config)
		_, err := Loader.KafkaLoaderEndEOF(configFile)
		Expect(err).To(BeNil())

		configFile2 := GetConfigPath("end2end_test_meta1_output_schema.yml")
		config2 := ParseConfigForTest(configFile2)
		createSchema(config2.Metadata.Schema)
		_, err = Loader.KafkaLoaderEndEOF(configFile2)
		Expect(err).To(BeNil())

		var count []int
		err = TestdbConn.Select(&count, fmt.Sprintf("SELECT COUNT(*) FROM %v.tbl_1_column_text", config2.Output.Schema))
		Expect(err).To(BeNil())
		Expect(len(count)).To(Equal(1))
		Expect(count[0]).To(Equal(len(messages) * 2))
	})

	It("gpss would insert gpss version into history table's version field", func() {
		version := getGpsscliVersion()
		//lines per partition
		numLines := 1000
		testString := "test string"

		testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_1_column_text(c1 TEXT);")

		configFile := GetConfigPath("simple_correct.yml")
		config := ParseConfigForTest(configFile)

		messages := make([]string, numLines)
		for j := 0; j < numLines; j++ {
			messages[j] = testString
		}
		KafkaWriteMessages(messages, config)

		_, err := Loader.KafkaLoaderEndEOF(configFile)
		Expect(err).Should(BeNil())

		var sql string
		result := make([]int, 0)
		beginOffset := make([]int, 0)
		htp := config.NewDefaultHistoryTableProvider()
		historyTable := htp.GetHistoryTable()
		sql = fmt.Sprintf("select max(endoffset) from %s where partitionid = %d", historyTable, 0)
		Expect(TestdbConn.Select(&result, sql)).Should(Succeed())
		sql = fmt.Sprintf("select min(beginoffset) from %s where partitionid = %d", historyTable, 0)
		Expect(TestdbConn.Select(&beginOffset, sql)).Should(Succeed())
		Expect(result[0] - beginOffset[0]).To(Equal(numLines))
		result = result[:0]
		sql = fmt.Sprintf("select count(*) from  %v where version<>'%v'", historyTable, version)
		Expect(TestdbConn.Select(&result, sql)).Should(Succeed())
		Expect(result[0]).To(Equal(0))
	})
	It("gpss would insert gpss version into history table's version field, and keep existed history table data without change", func() {
		version := getGpsscliVersion()
		testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_1_column_text(c1 TEXT);")
		configFile := GetConfigPath("simple_correct.yml")
		config := ParseConfigForTest(configFile)
		defaultProvider := config.NewDefaultHistoryTableProvider()

		source := &config.Source

		messages := make([]string, 100)
		for i := range messages {
			messages[i] = "test message"
		}
		TruncateTopic(source.Brokers, source.Topic, []int32{0})
		beginOffset := GetPartitionOffset(source.Brokers, source.Topic, 0)
		WriteToTopic(messages, source.Brokers, source.Topic, 0, kafka.OffsetBeginning)

		_, err := TestdbConn.CreateTable(defaultProvider.GetHistoryTable(), historyTableGpss130)
		Expect(err).To(BeNil())
		// Insert a history record to 1.3.0 history table for 20
		// messages to simulate loading by gpss 1.3.0.
		start, err := TestdbConn.GetDBTime()
		Expect(err).To(BeNil())
		time.Sleep(time.Second)
		end, err := TestdbConn.GetDBTime()
		Expect(err).To(BeNil())
		endOffset := beginOffset + 20
		sql := fmt.Sprintf("INSERT INTO %s VALUES ('%s', '%s', %d, %d, %d, '%s', '%s')",
			defaultProvider.GetHistoryTable(), start, end, beginOffset, endOffset, 0,
			source.Topic, "1.0")
		_, err = TestdbConn.Exec(sql)
		Expect(err).To(BeNil())

		_, err = Loader.KafkaLoaderEndEOF(configFile)
		Expect(err).To(BeNil())

		var ok bool
		ok, err = TestdbConn.CheckTableExist("public", defaultProvider.GetHistoryTable())
		Expect(err).To(BeNil())
		Expect(ok).To(BeTrue())
		var count []int
		err = TestdbConn.Select(&count, "SELECT COUNT(*) FROM tbl_1_column_text")
		Expect(err).To(BeNil())
		Expect(len(count)).To(Equal(1))
		Expect(count[0]).To(Equal(80))

		result := make([]int, 0)
		htp := config.NewDefaultHistoryTableProvider()
		historyTable := htp.GetHistoryTable()
		sql = fmt.Sprintf("select count(*) from  %v where version<>'%v'", historyTable, "1.0")
		Expect(TestdbConn.Select(&result, sql)).Should(Succeed())
		Expect(result[0]).To(BeNumerically(">=", 1))

		result = result[:0]
		sql = fmt.Sprintf("select count(*) from  %v where version<>'%v'", historyTable, version)
		Expect(TestdbConn.Select(&result, sql)).Should(Succeed())
		Expect(result[0]).To(Equal(1))
	})
})

var historyTableGpss130 = []db.ColumnDesc{
	{ColName: "startTime", ColType: "timestamptz", Distributed: false},
	{ColName: "endTime", ColType: "timestamptz", Distributed: false},
	{ColName: "beginOffset", ColType: "bigint", Distributed: false},
	{ColName: "endOffset", ColType: "bigint", Distributed: false}, //it records the next insert's beginning offset
	{ColName: "partitionID", ColType: "int", Distributed: true},
	{ColName: "topic", ColType: "text", Distributed: false},
	{ColName: "version", ColType: "text", Distributed: false},
}

func getGpsscliVersion() string {
	cliVersion := RunCommand(GetCliPath(), "--version")
	firstLineArray := strings.Split(strings.Split(cliVersion, "\n")[0], ",")
	versionMsg := firstLineArray[len(firstLineArray)-1]
	pureVersion := strings.TrimPrefix(versionMsg, cli.CliVersionMessage)
	return strings.Split(pureVersion, "-")[0]
}
