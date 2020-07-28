package ext

import (
	"fmt"
	"strings"

	"github.com/pivotal/gp-stream-server/server/controller/executor"
	"github.com/pivotal/gp-stream-server/version"

	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	"github.com/pivotal/gp-stream-server/server/format"
	"github.com/pivotal/gp-stream-server/utils/db"
	"github.com/pivotal/gp-stream-server/utils/exttable"
	"github.com/pivotal/gp-stream-server/utils/util"
	"github.com/pkg/errors"
)

// ExternalTableEngine implements the LoadEngine interface using gpdb
// external table mechanism.
type ExternalTableEngine struct {
	conn          db.GPDBConnection
	exec          executor.Executor
	config        *ExternalTableEngineConfig
	externalTable *exttable.GpfdistExtTable
}

// ExternalTableEngineConfig contains config information for external table.
type ExternalTableEngineConfig struct {
	GpfdistAddress string
	GpfdistEncrypt bool
	Prefix         string
	RandomExtTable bool
	NoReuse        bool
	JobKey         string
	ErrorLimit     string
}

func NewExternalTableEngine(conn db.GPDBConnection,
	config *ExternalTableEngineConfig) *ExternalTableEngine {
	return &ExternalTableEngine{
		conn:   conn,
		config: config,
	}
}

// InitEngineExecutor creates a ExternalTableEngine exector implementation of LoadEngine
func (e *ExternalTableEngine) InitEngineExecutor(container shared.ConfigCommonContainer, format format.Container) (err error) {
	conn := e.conn

	input := container.GetInput()
	output := container.GetOutput()
	metadata := container.GetMetadata()

	inputColumns := format.GetColumns()
	targetColumns, externalColumns := ParseColumnList(inputColumns, output)
	targetTable := db.GetQuotedSchemaTable(output.Schema, output.Table)
	metaSchema := metadata.Schema
	if metaSchema == "" {
		metaSchema = output.Schema
	}
	e.config.ErrorLimit = input.ErrorLimit.String()
	e.externalTable, err = PrepareExtTable(conn, metaSchema, format, output, e.config)
	if err != nil {
		return
	}
	extparams := executor.NewExternalTableParameter(targetTable, e.externalTable.QuotedTableName, conn)
	switch output.Mode {
	case shared.ModeInsert:
		e.exec = executor.NewInsertExecutor(extparams, targetColumns, externalColumns, input.Filter)
	case shared.ModeUpdate:
		if len(targetColumns) == 0 {
			targetColumns, err = GetTableColumnList(output.Schema, output.Table, conn)
			if err != nil {
				return
			}
		}

		if len(externalColumns) == 0 {
			externalColumns = targetColumns
		}

		e.exec = executor.NewMergeExecutor(true, extparams, output.MatchColumns,
			output.UpdateColumns, output.OrderColumns, targetColumns, externalColumns, output.UpdateCondition, "", input.Filter)

	case shared.ModeMerge:
		if len(targetColumns) == 0 {
			targetColumns, err = GetTableColumnList(output.Schema, output.Table, conn)
			if err != nil {
				return
			}
		}

		// These columns end up in "SELECT ... FROM external table" query.
		// We used to use "*" to include all columns but it's not possible
		// now as we do match and order in the insert stage. Copy target
		// column in this case.
		if len(externalColumns) == 0 {
			externalColumns = targetColumns
		}

		e.exec = executor.NewMergeExecutor(false, extparams, output.MatchColumns,
			output.UpdateColumns, output.OrderColumns, targetColumns, externalColumns, output.UpdateCondition, output.DeleteCondition, input.Filter)

	default:
		return fmt.Errorf("Invalid mode: %v", output.Mode)
	}

	return
}

// Check performas sanity check before real run using EXPLAIN query.
func (e *ExternalTableEngine) Check() error {
	fmtVersion, err := e.conn.GetGpfmtVersion()
	if err != nil {
		return util.ErrWrap(err, "Formatter check failed: gpss formatter version is too old")
	}
	arr := strings.Split(fmtVersion, "-")
	if len(arr) == 0 {
		return fmt.Errorf("Formatter check failed: formatter version error %s", fmtVersion)
	}
	fmtVersion = arr[0]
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
	fc format.Container, output *shared.ConfigOutput,
	config *ExternalTableEngineConfig) (externalTable *exttable.GpfdistExtTable, err error) {

	tableElementList := GetTableElementList(fc.GetColumns())
	errorLimit, err := shared.NewErrorLimit(config.ErrorLimit)
	if err != nil {
		return
	}
	errCount, errPercent, err := errorLimit.Get()
	if err != nil {
		return
	}
	// Create external table
	extTableDesc := &exttable.GpfdistExtTableDesc{
		SourceSchema:         output.Schema,
		SourceTable:          output.Table,
		DestSchema:           schema,
		DestTable:            "",
		TableElementList:     tableElementList,
		Option:               format.GetFormatOptions(fc),
		Format:               fc.GetFormat(),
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
func GetTableElementList(inputColumns []shared.Column) string {
	count := len(inputColumns)
	// input Columns for data API only have name, and it is used for
	// getting target columns in ext engine
	// Ext columns for data API always use 'like target table'
	for _, c := range inputColumns {
		if c.Type == shared.KeywordIgnored {
			count--
		}
	}
	if count == 0 {
		return ""
	}
	ignored := 0
	columns := make([]string, count)
	for i, c := range inputColumns {

		// serial will create additional tables,
		// replace with int instead.
		t := strings.ToLower(c.Type)
		if t == "serial" {
			t = "int"
		} else if t == "bigserial" {
			t = "bigint"
		}
		if c.Name == shared.KeywordIgnored {
			ignored++

			columns[i] = fmt.Sprintf("%s%v %s", shared.KeywordIgnored, ignored, t)
		} else {
			columns[i] = c.Name + " " + t
		}
	}
	return strings.Join(columns, ", ")
}

// ParseColumnList constructs the external table element list from
// input columns and output mapping.
func ParseColumnList(inputColumns []shared.Column,
	output *shared.ConfigOutput) ([]string, []string) {
	inputCount := len(inputColumns)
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
		for _, c := range inputColumns {
			if c.Name != shared.KeywordIgnored {
				targetColumns = append(targetColumns, c.Name)
				extColumns = append(extColumns, c.Name)
			}
		}
	}

	return targetColumns, extColumns
}

// GetRejected returns rejected row number
func (e *ExternalTableEngine) GetRejected(startTime string, endTime string) (rowsRejected int64, err error) {
	funcName := ""
	if e.externalTable.PersistentLog {
		funcName = "gp_read_persistent_error_log"
	} else {
		funcName = "gp_read_error_log"
	}
	sql := fmt.Sprintf(`SELECT COUNT(*) FROM %s('%s')`, funcName, e.externalTable.QuotedTableName)
	if startTime != "" {
		sql += fmt.Sprintf(` WHERE cmdtime >= '%v'`, startTime)
		if endTime != "" {
			sql += fmt.Sprintf(` AND cmdtime <= '%v'`, endTime)
		}
	}
	gpss.Glogger.Debug(sql)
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
		return exttable.DropExternalTable(e.externalTable.QuotedTableName, e.conn)
	}
	return nil
}

// GetEngineUniqueID returns unique id of engine
func (e *ExternalTableEngine) GetEngineUniqueID() (string, error) {
	if e.externalTable == nil {
		return "", errors.Errorf("External table has not been created for this engine yet.")
	}
	return e.externalTable.QuotedTableName, nil
}

// GetConnection returns database connection object
func (e *ExternalTableEngine) GetConnection() db.GPDBConnection {
	return e.conn
}

// GetErrorLogSQL returns sql statement to query the logged errors for this external
// table.
func (e *ExternalTableEngine) GetErrorLogSQL(startTime, endTime string) string {
	return exttable.GetErrorLogSQL(e.externalTable.QuotedTableName,
		startTime, endTime,
		e.externalTable.PersistentLog)
}
