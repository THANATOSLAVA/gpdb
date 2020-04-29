package ext

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/pivotal/gp-stream-server/server/controller/executor"
	"github.com/pivotal/gp-stream-server/version"

	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	"github.com/pivotal/gp-stream-server/server/format"

	"github.com/pivotal/gp-stream-server/utils/db"
	"github.com/pivotal/gp-stream-server/utils/exttable"
	"github.com/pivotal/gp-stream-server/utils/util"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
)

const (
	// KeywordIgnored is used when data source contains columns that
	// are not used in loading anyway
	KeywordIgnored = "__IGNORED__"

	// MsgErrorLimitIsInvalid is reported when error limit is not valid
	MsgErrorLimitIsInvalid = "ERROR_LIMIT is invalid"
)

// ExternalTableEngine implements the LoadEngine interface using gpdb
// external table mechanism.
type ExternalTableEngine struct {
	TargetTable   string
	ExternalTable string

	Mode string

	TargetColumns   []string
	ExternalColumns []string

	UpdateColumns []string
	MatchColumns  []string
	Condition     string

	conn db.GPDBConnection
	exec executor.Executor

	config *ExternalTableEngineConfig
}

// ExternalTableEngineConfig contains config information for external table.
type ExternalTableEngineConfig struct {
	GpfdistAddress string
	GpfdistEncrypt bool
	Prefix         string
	Format         format.Container
	RandomExtTable bool
	NoReuse        bool
	JobKey         string
}

// NewExternalTableEngine creates a ExternalTableEngine implementation of LoadEngine
func NewExternalTableEngine(conn db.GPDBConnection, container shared.ConfigCommonContainer,
	config *ExternalTableEngineConfig) (eng *ExternalTableEngine, err error) {
	engine := &ExternalTableEngine{
		conn:   conn,
		config: config,
	}

	input := container.GetInput()
	output := container.GetOutput()
	metadata := container.GetMetadata()

	engine.TargetColumns, engine.ExternalColumns = ParseColumnList(input, output)
	engine.TargetTable = db.GetQuotedSchemaTable(output.Schema, output.Table)
	metaSchema := metadata.Schema
	if metaSchema == "" {
		metaSchema = output.Schema
	}
	engine.ExternalTable, err = PrepareExtTable(conn, metaSchema, input, output, config)
	if err != nil {
		return nil, err
	}
	engine.Mode = output.Mode
	extparams := executor.NewExternalTableParameter(engine.TargetTable, engine.ExternalTable, engine.conn)
	switch engine.Mode {
	case shared.ModeInsert:
		engine.exec = executor.NewInsertExecutor(extparams, engine.TargetColumns, engine.ExternalColumns, input.Filter)
	case shared.ModeUpdate:
		if len(engine.TargetColumns) == 0 {
			engine.TargetColumns, err = GetTableColumnList(output.Schema, output.Table, engine.conn)
			if err != nil {
				return
			}
		}

		if len(engine.ExternalColumns) == 0 {
			engine.ExternalColumns = engine.TargetColumns
		}

		engine.exec = executor.NewMergeExecutor(true, extparams, output.MatchColumns,
			output.UpdateColumns, output.OrderColumns, engine.TargetColumns, engine.ExternalColumns, output.UpdateCondition, "", input.Filter)

	case shared.ModeMerge:
		if len(engine.TargetColumns) == 0 {
			engine.TargetColumns, err = GetTableColumnList(output.Schema, output.Table, engine.conn)
			if err != nil {
				return
			}
		}

		// These columns end up in "SELECT ... FROM external table" query.
		// We used to use "*" to include all columns but it's not possible
		// now as we do match and order in the insert stage. Copy target
		// column in this case.
		if len(engine.ExternalColumns) == 0 {
			engine.ExternalColumns = engine.TargetColumns
		}

		engine.exec = executor.NewMergeExecutor(false, extparams, output.MatchColumns,
			output.UpdateColumns, output.OrderColumns, engine.TargetColumns, engine.ExternalColumns, output.UpdateCondition, output.DeleteCondition, input.Filter)

	default:
		return nil, fmt.Errorf("Invalid mode: %v", output.Mode)
	}

	return engine, err
}

// Check performas sanity check before real run using EXPLAIN query.
func (e *ExternalTableEngine) Check() error {
	fmtVersion, err := e.conn.GetGpfmtVersion()
	if err != nil {
		return util.ErrWrap(err, "Formatter check failed: gpss formatter version is too old")
	}
	gpssVersion := version.GetBuildTag()
	if fmtVersion != gpssVersion {
		return fmt.Errorf("Formatter check failed: gpss version %s doesn't match formatter version %s", gpssVersion, fmtVersion)
	}
	return e.exec.Check()
}

// GetTableColumnList queries catalog table and returns column list for target table.
func GetTableColumnList(schema, table string, conn db.GPDBConnection) (columns []string, err error) {
	types, err := conn.DescribeTable(schema, table)
	if err != nil {
		err = util.ErrWrapf(err, "Fail to DescribeTable for %s.%s", schema, table)
		return
	}

	columns = make([]string, len(types))
	for i, column := range types {
		columns[i] = column.Name()
	}
	return
}

// PrepareExtTable creates external table needed for the engine, performs recreate
// and reuse if possible.
func PrepareExtTable(conn db.GPDBConnection, schema string,
	input *shared.ConfigInput,
	output *shared.ConfigOutput, config *ExternalTableEngineConfig) (externalTable string, err error) {
	var errCount int64
	var errPercent int
	if strings.HasSuffix(input.ErrorLimit, "%") {
		errCount = 0
		errPercent, err = strconv.Atoi(strings.TrimSuffix(input.ErrorLimit, "%"))
		if err != nil {
			err = util.ErrWrap(err, MsgErrorLimitIsInvalid)
			return
		}
	} else {
		errPercent = 0
		errCount, err = strconv.ParseInt(input.ErrorLimit, 10, 64)
		if err != nil {
			err = util.ErrWrap(err, MsgErrorLimitIsInvalid)
			return
		}
	}

	tableElementList := GetTableElementList(input)
	// Create external table
	extTableDesc := &exttable.GpfdistExtTableDesc{
		SourceSchema:         output.Schema,
		SourceTable:          output.Table,
		DestSchema:           schema,
		DestTable:            "",
		TableElementList:     tableElementList,
		Option:               format.GetFormatOption(config.Format),
		Format:               config.Format.GetFormat(),
		Address:              config.GpfdistAddress,
		Encrypted:            config.GpfdistEncrypt,
		AppPrefix:            config.Prefix,
		ErrorLimitCount:      errCount,
		ErrorLimitPercentage: int32(errPercent),
		RandomExtTable:       config.RandomExtTable,
		JobKey:               config.JobKey,
	}

	err = extTableDesc.DecideDestSchemaAndTable(schema)
	if err != nil {
		return
	}

	externalTable, err = exttable.CreateExtTable(extTableDesc, conn, config.NoReuse)
	return
}

// GetTableElementList constructs the element list in engine SQL query.
// For insert executor, INSERT INTO table (ELEMENT LIST).
func GetTableElementList(input *shared.ConfigInput) string {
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

// ParseColumnList constructs the external table element list from
// input columns and output mapping.
func ParseColumnList(input *shared.ConfigInput,
	output *shared.ConfigOutput) ([]string, []string) {
	inputCount := len(input.Option.Columns)
	outputCount := len(output.Mapping)
	if inputCount == 0 && outputCount == 0 {
		return nil, nil
	}

	targetColumns := make([]string, 0)
	extColumns := make([]string, 0)
	if outputCount > 0 {
		for _, c := range output.Mapping {
			targetColumns = append(targetColumns, c.Name)
			extColumns = append(extColumns, c.Expression)
		}
		//append match and update columns which are not included in mapping
		muColumns := append(output.MatchColumns, output.UpdateColumns...)
		if len(muColumns) > 0 {
			colMap := make(map[string]bool)
			for _, m := range output.Mapping {
				colMap[m.Name] = true
			}
			for _, col := range muColumns {
				if !colMap[col] {
					targetColumns = append(targetColumns, col)
					extColumns = append(extColumns, col)
					colMap[col] = true
				}
			}
		}
	} else if inputCount > 0 {
		for _, c := range input.Option.Columns {
			if c.Name != KeywordIgnored {
				targetColumns = append(targetColumns, c.Name)
				extColumns = append(extColumns, c.Name)
			}
		}
	}

	return targetColumns, extColumns
}

// GetRejected returns rejected row number
func (e *ExternalTableEngine) GetRejected(startTime string, endTime string) (rowsRejected int64, err error) {
	sql := fmt.Sprintf(`SELECT count(*) from gp_read_error_log('%s')
	WHERE cmdtime >= '%v'
	AND cmdtime <= '%v'`, e.ExternalTable, startTime, endTime)
	gplog.Debug(sql)

	err = e.conn.Get(&rowsRejected, sql)
	err = util.ErrWrap(err, "Fail to get rejected count")
	return
}

// Execute executes sql and returns affected row number
func (e *ExternalTableEngine) Execute() (affected int64, err error) {
	result, err := e.exec.Exec()
	if err != nil {
		return
	}
	affected, err = result.RowsAffected()
	return
}

// Begin begins transaction
func (e *ExternalTableEngine) Begin() error {
	return e.conn.Begin()
}

// Commit commits transaction
func (e *ExternalTableEngine) Commit() error {
	return e.conn.Commit()
}

// Rollback rollbacks transaction
func (e *ExternalTableEngine) Rollback() error {
	return e.conn.Rollback()
}

// Clean drops external table if using random external table feature
func (e *ExternalTableEngine) Clean() error {
	if e.config.RandomExtTable {
		return exttable.DropExternalTable(e.ExternalTable, e.conn)
	}
	return nil
}

// GetTargetTable return target table name
func (e *ExternalTableEngine) GetTargetTable() string {
	return e.TargetTable
}

// GetEngineUniqueID returns unique id of engine
func (e *ExternalTableEngine) GetEngineUniqueID() string {
	return e.ExternalTable
}

// GetConnection returns database connection object
func (e *ExternalTableEngine) GetConnection() db.GPDBConnection {
	return e.conn
}
