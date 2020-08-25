package ext

import (
	"fmt"
	"strings"

	"github.com/greenplum-db/pq"
	"github.com/pivotal/gp-stream-server/server/engine/executor"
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

	//stagingTable *executor.TableExpression
	stagingExec executor.Executor
	//backupTable  *executor.TableExpression
	backupExec executor.Executor
	truncate   string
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
	Staging        bool
}

// GetBackupTableName returns the name of backup table according to config key
func GetBackupTableName(key string) string {
	return "gpssbackup_" + key
}

// NewExternalTableEngine creates ExternalTableEngine instance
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
	columnMapping := ParseColumnList(inputColumns, output)
	if len(columnMapping) == 0 {
		var types []db.ColumnType
		types, err = e.conn.DescribeTable(output.Schema, output.Table)
		if err != nil {
			return
		}

		for _, column := range types {
			name := column.Name()
			columnMapping[name] = name
		}
	}

	metaSchema := metadata.Schema
	if metaSchema == "" {
		metaSchema = output.Schema
	}
	e.config.ErrorLimit = input.ErrorLimit.String()
	e.externalTable, err = PrepareExtTable(conn, metaSchema, format, output, e.config)
	if err != nil {
		return
	}

	var srcTable *executor.TableExpression
	targetTable := executor.NewTableExpression(output.Schema, output.Table)
	extTable := executor.NewTableExpression(metaSchema, e.externalTable.Desc.DestTable)
	if e.config.Staging {
		stagingTable := executor.NewTempTableExpresion()
		stagingTableQuery := executor.NewCreateTableQuery(stagingTable, extTable, true)
		_, err = conn.Exec(stagingTableQuery.Construct())
		if err != nil {
			return
		}
		backupTableName := GetBackupTableName(e.config.JobKey)
		var exist bool
		exist, err = conn.CheckTableExist(metaSchema, backupTableName)
		if err != nil {
			return
		}
		backupTable := executor.NewTableExpression(metaSchema, backupTableName)
		if !exist {
			backupTableQuery := executor.NewCreateTableQuery(backupTable, stagingTable, false)
			_, err = conn.Exec(backupTableQuery.Construct())
			if err != nil {
				return
			}
		}

		e.stagingExec, _ = executor.NewInsertExecutor(conn, stagingTable, extTable, nil, "")
		e.backupExec, _ = executor.NewInsertExecutor(conn, backupTable, stagingTable, nil, "")
		srcTable = stagingTable
		e.truncate = executor.NewTruncateQuery(stagingTable).Construct()
	} else {
		srcTable = extTable
	}

	switch output.Mode {
	case shared.ModeInsert:
		e.exec, err = executor.NewInsertExecutor(conn, targetTable, srcTable, columnMapping, input.Filter)
	case shared.ModeUpdate:
		e.exec, err = executor.NewUpdateExecutor(conn, targetTable, srcTable, output.MatchColumns, output.UpdateColumns, output.OrderColumns,
			columnMapping, output.UpdateCondition, input.Filter)
	case shared.ModeMerge:
		e.exec, err = executor.NewMergeExecutor(conn, targetTable, srcTable, output.MatchColumns, output.UpdateColumns, output.OrderColumns,
			columnMapping, output.UpdateCondition, output.DeleteCondition, input.Filter)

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

// ParseColumnList returns the column list of external table as Map
func ParseColumnList(inputColumns []shared.Column,
	output *shared.ConfigOutput) (columnMapping executor.Mapping) {
	columnMapping = make(executor.Mapping)
	if len(output.Mapping) > 0 {
		for _, m := range output.Mapping {
			columnMapping[m.Name] = m.Expression
		}
		columnMapping.Append(output.MatchColumns)
		columnMapping.Append(output.UpdateColumns)
		columnMapping.Append(output.OrderColumns)
	} else if len(inputColumns) > 0 {
		for _, m := range inputColumns {
			if m.Name != shared.KeywordIgnored {
				columnMapping[m.Name] = m.Name
			}
		}
	}
	return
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

func shouldRedirect(err error) bool {
	_, ok := err.(*pq.Error)
	return ok
}

type LogicalErrorRedirected struct {
	err error
}

func (r *LogicalErrorRedirected) Error() string {
	return r.err.Error()
}

// Execute executes sql and returns affected row number
func (e *ExternalTableEngine) Execute() (affected int64, err error) {
	if e.config.Staging {
		_, err = e.stagingExec.Exec()
		if err != nil {
			return
		}
		defer func() {
			_, _ = e.conn.Exec(e.truncate)
		}()

		_, err = e.conn.Exec("SAVEPOINT stage")
		if err != nil {
			return
		}
	}

	result, err := e.exec.Exec()
	if err != nil {
		if e.config.Staging && shouldRedirect(err) {
			originalError := err
			_, err = e.conn.Exec("ROLLBACK TO SAVEPOINT stage")
			if err != nil {
				return
			}
			_, err = e.backupExec.Exec()
			if err != nil {
				return
			}
			err = &LogicalErrorRedirected{err: originalError}
			return
		}
		return
	}
	affected, _ = result.RowsAffected()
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
