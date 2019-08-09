package kafkaload

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/pivotal/gp-stream-server/server/controller/executor"

	"github.com/pivotal/gp-stream-server/common/kafkaconfig"
	"github.com/pivotal/gp-stream-server/kafkaload/format"

	"github.com/pivotal/gp-stream-server/utils/db"
	"github.com/pivotal/gp-stream-server/utils/exttable"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
)

type ExternalTableEngine struct {
	TargetTable   string
	ExternalTable string
	TempTable     string

	Mode string

	TargetColumns   []string
	ExternalColumns []string

	UpdateColumns []string
	MatchColumns  []string
	Condition     string

	conn db.GPDBConnection
	exec executor.Executor

	jobconfig *JobConfig
}

type JobConfig struct {
	GpfdistAddress string
	Prefix         string
	Format         format.Format
	RandomExtTable bool
	NoReuse        bool
}

func NewExternalTableEngine(conn db.GPDBConnection, config *kafkaconfig.Config, jobcfg *JobConfig) *ExternalTableEngine {
	engine := &ExternalTableEngine{
		conn:      conn,
		jobconfig: jobcfg,
	}

	input := &config.Kafka.Input
	output := &config.Kafka.Output
	engine.TargetColumns, engine.ExternalColumns = parseColumnList(input, output)
	engine.TargetTable = db.GetQuotedSchemaTable(output.Schema, output.Table)
	metaSchema := config.Kafka.Metadata.Schema
	if metaSchema == "" {
		metaSchema = output.Schema
	}
	engine.ExternalTable, engine.TempTable = prepareTables(conn, metaSchema, input, output, jobcfg)
	extCTE := generateExtCTE(output, engine.ExternalTable)

	engine.Mode = strings.ToUpper(output.Mode)
	switch engine.Mode {
	case "INSERT":
		engine.exec = executor.NewInsertExecutor(engine.TargetTable, engine.ExternalTable,
			engine.TargetColumns, engine.ExternalColumns, output.Filter, engine.conn)
	case "UPDATE":
		engine.exec = executor.NewUpdateExecutor(engine.TargetTable, engine.ExternalTable, extCTE,
			output.MatchColumns, output.UpdateColumns, output.UpdateCondition, engine.conn)
	case "MERGE":
		if len(engine.TargetColumns) == 0 {
			engine.TargetColumns = getTableColumnList(output.Schema, output.Table, engine.conn)
		}
		engine.exec = executor.NewMergeExecutor(engine.TargetTable, engine.TempTable, engine.ExternalTable,
			output.MatchColumns, output.UpdateColumns, engine.TargetColumns, engine.ExternalColumns, output.UpdateCondition, engine.conn)
	default:
		gplog.Fatal(fmt.Errorf("Invalid mode: %v", output.Mode), "")
	}
	err := engine.exec.Check()
	gplog.FatalOnError(err, "Check executor failed")
	return engine
}

func getTableColumnList(schema, table string, conn db.GPDBConnection) []string {
	types, err := conn.DescribeTable(schema, table)
	gplog.FatalOnError(err, "Fail to DescribeTable for %s.%s", schema, table)

	columns := make([]string, len(types))
	for i, column := range types {
		columns[i] = column.Name()
	}
	return columns
}

func prepareTables(conn db.GPDBConnection, schema string,
	input *kafkaconfig.ConfigKafkaInput,
	output *kafkaconfig.ConfigKafkaOutput, jobcfg *JobConfig) (externalTable string, tempTable string) {
	var errCount int64
	var errPercent int
	var err error
	if strings.HasSuffix(input.ErrorLimit, "%") {
		errCount = 0
		errPercent, err = strconv.Atoi(strings.TrimSuffix(input.ErrorLimit, "%"))
		gplog.FatalOnError(err, "ERROR_LIMIT is invalid")
	} else {
		errPercent = 0
		errCount, err = strconv.ParseInt(input.ErrorLimit, 10, 64)
		gplog.FatalOnError(err, "ERROR_LIMIT is invalid")
	}

	tableElementList := getTableElementList(input)
	// Create external table
	extTableDesc := &exttable.GpfdistExtTableDesc{
		SourceSchema:         output.Schema,
		SourceTable:          output.Table,
		DestSchema:           schema,
		DestTable:            "",
		TableElementList:     tableElementList,
		Encrypted:            false,
		Option:               format.GetFormatOption(jobcfg.Format),
		Format:               jobcfg.Format.GetFormat(),
		Address:              jobcfg.GpfdistAddress,
		AppPrefix:            jobcfg.Prefix,
		ErrorLimitCount:      errCount,
		ErrorLimitPercentage: int32(errPercent),
		RandomExtTable:       jobcfg.RandomExtTable,
	}

	extTableDesc.DecideDestSchemaAndTable(schema)
	externalTable = exttable.CreateExtTable(extTableDesc, conn, jobcfg.NoReuse)
	if output.Mode == "MERGE" {
		hash := extTableDesc.CalculateTableNameHash()
		tempTable = "gpsstmp_" + hash
		targetTable := db.GetQuotedSchemaTable(output.Schema, output.Table)
		sql := fmt.Sprintf("CREATE TEMP TABLE %s (LIKE %s)", tempTable, targetTable)
		_, err = conn.Exec(sql)
		gplog.FatalOnError(err, "Fail to create temp table")
	}

	return
}

func getTableElementList(input *kafkaconfig.ConfigKafkaInput) string {
	count := len(input.Option.Columns)
	if count == 0 {
		return ""
	}
	ignored := 0
	columns := make([]string, count)
	for i, c := range input.Option.Columns {

		// serial will create additional tables,
		// replace with int instead.
		t := strings.ToLower(c.Type)
		if t == "serial" {
			t = "int"
		} else if t == "bigserial" {
			t = "bigint"
		}
		if c.Name == KeywordIgnored {
			ignored++

			columns[i] = fmt.Sprintf("%s%v %s", KeywordIgnored, ignored, t)
		} else {
			columns[i] = c.Name + " " + t
		}
	}
	return strings.Join(columns, ", ")
}

func generateExtCTE(output *kafkaconfig.ConfigKafkaOutput, exttable string) string {
	if len(output.Mapping) == 0 {
		return ""
	}

	targetColumns := make([]string, 0)
	expColumns := make([]string, 0)
	for _, c := range output.Mapping {
		targetColumns = append(targetColumns, c.Name)
		expColumns = append(expColumns, c.Expression)
	}

	extCTE := fmt.Sprintf("WITH ext_cte(%s) AS (SELECT %s FROM %s)",
		strings.Join(targetColumns, ","),
		strings.Join(expColumns, ","), exttable)

	return extCTE
}

func parseColumnList(input *kafkaconfig.ConfigKafkaInput,
	output *kafkaconfig.ConfigKafkaOutput) ([]string, []string) {
	inputCount := len(input.Option.Columns)
	outputCount := len(output.Mapping)
	if inputCount == 0 && outputCount == 0 {
		return nil, nil
	}

	targetColumns := make([]string, 0)
	extColumns := make([]string, 0)
	validCount := 0
	if outputCount > 0 {
		for _, c := range output.Mapping {
			targetColumns = append(targetColumns, c.Name)
			extColumns = append(extColumns, c.Expression)
			validCount++
		}
	} else if inputCount > 0 {
		for _, c := range input.Option.Columns {
			if c.Name != KeywordIgnored {
				targetColumns = append(targetColumns, c.Name)
				extColumns = append(extColumns, c.Name)
				validCount++
			}
		}
	}

	return targetColumns, extColumns
}

func (e *ExternalTableEngine) GetRejected(startTime string, endTime string) int64 {
	sql := fmt.Sprintf(`SELECT count(*) from gp_read_error_log('%s')
	WHERE cmdtime >= '%v'
	AND cmdtime <= '%v'`, e.ExternalTable, startTime, endTime)
	gplog.Info(sql)

	var rowsRejected int64
	err := e.conn.Get(&rowsRejected, sql)
	gplog.FatalOnError(err, "Fail to get rejected count")
	return rowsRejected
}

func (e *ExternalTableEngine) Execute() (affected int64) {
	result, err := e.exec.Exec()
	gplog.FatalOnError(err, "Execute failed")
	affected, _ = result.RowsAffected()
	return
}

func (e *ExternalTableEngine) Begin() {
	e.conn.MustBegin()
}

func (e *ExternalTableEngine) Commit() {
	e.conn.MustCommit()
}

func (e *ExternalTableEngine) Rollback() {
	e.conn.MustRollback()
}

func (e *ExternalTableEngine) Clean() {
	if e.jobconfig.RandomExtTable {
		exttable.DropExternalTable(e.ExternalTable, e.conn)
	}
}
