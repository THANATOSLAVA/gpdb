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

const (
	ErrMsgGpfmtTooOld          = "Formatter check failed: the version of gpss extension version is too old. Please run 'drop extension gpss;' to reload the extension."
	ErrMsgGpfmtVersionError    = "Formatter check failed: formatter version error '%s'. Consider to run 'drop extension gpss;' to reload the extension."
	ErrMsgGpfmtVersionNotMatch = "Formatter check failed: gpss version '%s' doesn't match formatter version '%s'. Consider to run 'drop extension gpss;' to reload the extension."
	ErrMsgGpdfTooOld           = "Formatter check failed: the version of dataflow extension version is too old. Please run 'drop extension dataflow;' to reload the extension."
	ErrMsgGpdfVersionError     = "Formatter check failed: formatter version error '%s'. Consider to run 'drop extension dataflow;' to reload the extension."
	ErrMsgGpdfVersionNotMatch  = "Formatter check failed: gpss version '%s' doesn't match formatter version '%s'. Consider to run 'drop extension dataflow;' to reload the extension."
	ErrRecoverDisabled         = "Recover failing batch is enabled before. Please either drop backup table or enable recover failing batch option."
)

// ExternalTableEngine implements the LoadEngine interface using gpdb
// external table mechanism.
type ExternalTableEngine struct {
	conn          db.GPDBConnection
	exec          executor.Executor
	config        *ExternalTableEngineConfig
	externalTable *exttable.GpfdistExtTable

	stagingExec  executor.Executor
	backupExec   executor.Executor
	recoveryExec executor.Executor

	truncateExec executor.Executor

	stagingTableName *executor.TableExpression
}

// ExternalTableEngineConfig contains config information for external table engine.
type ExternalTableEngineConfig struct {
	ExtTableConfig              exttable.ExternalTableConfig
	Reuse                       bool
	Staging                     bool
	AutoRecover                 bool
	IncludeErrorProcessInDryRun bool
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
// Here we initialize all necessary tables and structs to build and check SQL statements.
//
// For a normal load, we have
// 1. External table, columns(a,b,c) defined by Input section
// 2. Output table, columns(x,y,z) defined by Output section
// If staging(SAVE_FAILING_BATCH) is enabled,
// 3. Staging table(a,b,c)
// 4. Backup table(x,y,z,gpss_expression_error)
//
// If auto recover is enabled,
// 5. UDF associates with this job is created.
func (e *ExternalTableEngine) InitEngineExecutor(container shared.ConfigCommonContainer, format format.Container) (err error) {
	conn := e.conn
	version, err := conn.GetGPDBVersion()
	if err != nil {
		return err
	}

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
	e.config.ExtTableConfig.ErrorLimit = input.ErrorLimit.String()
	e.externalTable, err = PrepareExtTable(conn, metaSchema, format, output, e.config)
	if err != nil {
		return
	}

	var srcTable *executor.TableExpression
	targetTable := executor.NewTableExpression(output.Schema, output.Table)
	extTable := executor.NewTableExpression(metaSchema, e.externalTable.Desc.DestTable)
	if e.config.Staging {
		// External table -> Staging table, without expression.
		stagingTable := executor.NewTempTableExpresion()
		e.stagingTableName = stagingTable
		stagingTableQuery := executor.NewCreateTableQuery(stagingTable, extTable, true)
		_, err = conn.Exec(stagingTableQuery.Construct())
		if err != nil {
			return
		}
		e.stagingExec, _ = executor.NewInsertExecutor(stagingTable, extTable, nil, "")
		srcTable = stagingTable
		e.truncateExec = executor.NewSimpleExecutor(executor.NewTruncateQuery(stagingTable))

		// Prepare backup table to store dirty data
		backupTableName := GetBackupTableName(e.config.ExtTableConfig.JobKey)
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

		// First check if backup table has gpss_expression_error column
		var backupColumns []db.ColumnType
		var found bool
		backupColumns, err = conn.DescribeTable(metaSchema, backupTableName)
		if err != nil {
			return
		}
		for _, c := range backupColumns {
			if c.Name() == "gpss_expression_error" {
				found = true
				break
			}
		}

		if !e.config.AutoRecover {
			if found {
				// AutoRecover is enabled before, we can't continue because gpss_expression_error
				// will not be popluated here.
				err = errors.New(ErrRecoverDisabled)
				return
			}
			// AutoRecover not enabled, simply save all rows to backup table
			e.backupExec, _ = executor.NewInsertExecutor(backupTable, stagingTable, nil, "")
		} else {
			// AutoReocver enabled. Save all rows to backup table and use a UDF
			// to test for expression error.

			if !found {
				// Backup table created by previous save failing batch feature.
				// So gpss_expression_error is missing.
				auxColumn := executor.NewColumnExpression("gpss_expression_error", "text")
				alterQuery := executor.NewAddColumnQuery(backupTable, auxColumn)
				_, err = conn.Exec(alterQuery.Construct())
				if err != nil {
					return
				}
			}

			// Create a UDF to test whether the expressions can be executed without error.
			var columns []db.ColumnType
			columns, err = conn.DescribeTable(metaSchema, e.externalTable.Desc.DestTable)
			if err != nil {
				return
			}
			columnNames := make([]string, len(columns))
			for i, c := range columns {
				columnNames[i] = c.Name()
			}

			transformTest := executor.SimpleExpression("gpss_expr_test_" + e.config.ExtTableConfig.JobKey)
			createudf := executor.CreateExpressionTestUDF(transformTest, extTable, columnMapping, int(version.Major))
			_, err = conn.Exec(createudf)
			if err != nil {
				return
			}

			columnExprs := executor.ToSimpleExprs(columnNames)
			udf := executor.NewTableExpression(metaSchema, transformTest.String())

			if found {
				// gpss_expression_error column exists in backup table, no need to update
				// previously saved data.
				e.backupExec, _ = executor.NewBackupExecutor(backupTable, stagingTable, udf)
			} else {
				// gpss_expression_error column is missing and added just now, we need to
				// update previously saved failed batch data.
				backupColumnNames := make([]string, len(backupColumns))
				for i, c := range backupColumns {
					backupColumnNames[i] = c.Name()
				}
				e.backupExec, _ = executor.NewBackupUpdateExecutor(backupTable, stagingTable, udf,
					"gpss_expression_error", backupColumnNames)
			}

			validCondition := executor.SimpleExpression("gpss_expression_error is null")
			// After backup, recover the "clean" rows from backup table. Leave "dirty" rows.
			e.recoveryExec, err = executor.NewRecoveryExecutor(stagingTable, backupTable, columnExprs, validCondition)
			if err != nil {
				return err
			}
		}
	} else {
		srcTable = extTable
	}

	switch output.Mode {
	case shared.ModeInsert:
		e.exec, err = executor.NewInsertExecutor(targetTable, srcTable, columnMapping, input.Filter)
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
		return util.ErrWrapf(err, ErrMsgGpfmtTooOld)
	}
	arr := strings.Split(fmtVersion, "-")
	if len(arr) == 0 {
		return fmt.Errorf(ErrMsgGpfmtVersionError, fmtVersion)
	}
	gpss.Glogger.Debugf("fmt version: %v", arr)
	fmtVersion = arr[0]

	gpssVersion := version.GetBuildTag()
	gpss.Glogger.Debugf("gpssversion: %v, fmtVersion: %v", gpssVersion, fmtVersion)

	if fmtVersion != gpssVersion {
		return fmt.Errorf(ErrMsgGpfmtVersionNotMatch, gpssVersion, fmtVersion)
	}

	dfVersion, err := e.conn.GetDataflowVersion()
	if err != nil {
		return util.ErrWrapf(err, ErrMsgGpdfTooOld)
	}
	arr = strings.Split(dfVersion, "-")
	if len(arr) == 0 {
		return fmt.Errorf(ErrMsgGpdfVersionError, dfVersion)
	}
	dfVersion = arr[0]
	if dfVersion != gpssVersion {
		return fmt.Errorf(ErrMsgGpdfVersionNotMatch, gpssVersion, dfVersion)
	}

	err = e.exec.Check(e.conn)
	if err != nil {
		return err
	}
	if e.config.Staging {
		err = e.stagingExec.Check(e.conn)
		if err != nil {
			return err
		}
		err = e.backupExec.Check(e.conn)
		if err != nil {
			return err
		}
		if e.config.AutoRecover {
			err = e.recoveryExec.Check(e.conn)
			if err != nil {
				return err
			}
		}
	}
	return nil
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
	// Create external table
	extTableDesc := &exttable.GpfdistExtTableDesc{
		SourceSchema:     output.Schema,
		SourceTable:      output.Table,
		DestSchema:       schema,
		DestTable:        "",
		TableElementList: tableElementList,
		Option:           format.GetFormatOptions(fc),
		Format:           fc.GetFormat(),
		Config:           config.ExtTableConfig,
	}

	err = extTableDesc.DecideDestSchemaAndTable(schema, !config.Reuse)
	if err != nil {
		return
	}

	externalTable, err = exttable.CreateExtTable(extTableDesc, conn, config.Reuse)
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
		_, err = e.stagingExec.Exec(e.conn)
		if err != nil {
			return
		}
		defer func() {
			_, err1 := e.truncateExec.Exec(e.conn)
			if err1 != nil {
				gpss.Glogger.Warn("Truncate failed: %v+", err)
			}
		}()
		// Open a SAVEPOINT to avoid termination of transaction due to error
		_, err = e.conn.Exec("SAVEPOINT stage")
		if err != nil {
			return
		}
	}
	result, err := e.exec.Exec(e.conn)
	if err != nil || e.config.IncludeErrorProcessInDryRun {
		if e.config.Staging && (shouldRedirect(err) || e.config.IncludeErrorProcessInDryRun) {
			originalError := err
			_, err = e.conn.Exec("ROLLBACK TO SAVEPOINT stage")
			if err != nil {
				return
			}
			// Redirect all data from staging table to backup table.
			// Test for expression error for each row if auto recovery is enabled.
			_, err = e.backupExec.Exec(e.conn)
			if err != nil {
				return
			}

			if e.config.AutoRecover {
				// Load valid data into staging table again, leave error data in backup table.
				_, err = e.recoveryExec.Exec(e.conn)
				if err != nil {
					err = util.ErrWrap(err, "auto recover failed")
					return
				}
				// After recovery, staging table contains only valid data.
				// Do executor again.
				result, err = e.exec.Exec(e.conn)
				if err != nil {
					err = util.ErrWrap(err, "auto recover failed")
					return
				}
				affected, _ = result.RowsAffected()
			}

			if !e.config.IncludeErrorProcessInDryRun {
				err = &LogicalErrorRedirected{err: originalError}
			}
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
	if !e.config.Reuse {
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

// GetExtTable retuns the external table
func (e *ExternalTableEngine) GetExtTable() *exttable.GpfdistExtTable {
	return e.externalTable
}

// GetStageTable returns stage table
func (e *ExternalTableEngine) GetStageTable() string {
	if e.stagingTableName != nil {
		return e.stagingTableName.String()
	}
	return ""
}
