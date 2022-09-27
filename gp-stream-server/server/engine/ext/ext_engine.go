package ext

import (
	"database/sql"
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

const (
	TIMESTAMP_COLUMN        = "gpss_save_timestamp"
	EXPRESSION_ERROR_COLUMN = "gpss_expression_error"
)

type execStatus struct {
	exec    executor.Executor
	enabled bool
}

type recoveryExecutor struct {
	tempStagingExec  executor.Executor
	recoveryExec     executor.Executor
	tempTruncateExec executor.Executor
}

// ExternalTableEngine implements the LoadEngine interface using gpdb
// external table mechanism.
type ExternalTableEngine struct {
	conn          db.GPDBConnection
	config        *ExternalTableEngineConfig
	externalTable *exttable.GpfdistExtTable

	stagingExec   executor.Executor
	backupExecs   map[string]executor.Executor // target table to backup executor
	recoveryExecs map[string]recoveryExecutor  // target table to recovery executor

	truncateExec executor.Executor

	stagingTableName *executor.TableExpression
	tableExecs       map[string]*execStatus //target table to executor with status
}

// ExternalTableEngineConfig contains config information for external table engine.
type ExternalTableEngineConfig struct {
	ExtTableConfig              exttable.ExternalTableConfig
	Reuse                       bool
	Staging                     bool
	AutoRecover                 bool
	IncludeErrorProcessInDryRun bool
	MultiOutputs                bool
}

// GetBackupTableName returns the name of backup table according to config key
func GetBackupTableName(key string) string {
	return "gpssbackup_" + key
}

// NewExternalTableEngine creates ExternalTableEngine instance
func NewExternalTableEngine(conn db.GPDBConnection,
	config *ExternalTableEngineConfig) *ExternalTableEngine {
	return &ExternalTableEngine{
		conn:          conn,
		config:        config,
		tableExecs:    make(map[string]*execStatus),
		backupExecs:   make(map[string]executor.Executor),
		recoveryExecs: make(map[string]recoveryExecutor),
	}
}

func (e *ExternalTableEngine) initStagingExecutor(extTable *executor.TableExpression) (stagingTable *executor.TableExpression, err error) {
	// External table -> Staging table, without expression.
	stagingTable = executor.NewTempTableExpresion()
	stagingTableQuery := executor.NewCreateTableQuery(stagingTable, extTable, true)
	_, err = e.conn.Exec(stagingTableQuery.Construct())
	return
}

func (e *ExternalTableEngine) prepareBackupTable(key string, stagingTable *executor.TableExpression) (backupTable *executor.TableExpression, err error) {
	// Prepare backup table to store dirty data
	backupTableName := GetBackupTableName(key)
	var exist bool
	metaSchema := e.externalTable.Desc.DestSchema
	exist, err = e.conn.CheckTableExist(metaSchema, backupTableName)
	if err != nil {
		return
	}

	backupTable = executor.NewTableExpression(metaSchema, backupTableName)
	if !exist {
		backupTableQuery := executor.NewCreateTableQuery(backupTable, stagingTable, false)
		_, err = e.conn.Exec(backupTableQuery.Construct())
		if err != nil {
			return
		}
	}
	return
}

func (e *ExternalTableEngine) findExpressionErrorColumn(tableName string) (found bool) {
	var backupColumns []db.ColumnType
	backupColumns, err := e.conn.DescribeTable(e.externalTable.Desc.DestSchema, tableName)
	if err != nil {
		return
	}
	for _, c := range backupColumns {
		if c.Name() == EXPRESSION_ERROR_COLUMN {
			found = true
			break
		}
	}
	return
}

func (e *ExternalTableEngine) findTimeStampColumn(tableName string) (found bool) {
	var backupColumns []db.ColumnType
	backupColumns, err := e.conn.DescribeTable(e.externalTable.Desc.DestSchema, tableName)
	if err != nil {
		return
	}
	for _, c := range backupColumns {
		if c.Name() == TIMESTAMP_COLUMN {
			found = true
			break
		}
	}
	return
}

func (e *ExternalTableEngine) getColumnNames(schema, table string) (colNames []string, err error) {
	var columns []db.ColumnType
	columns, err = e.conn.DescribeTable(schema, table)
	if err != nil {
		return
	}
	colNames = make([]string, len(columns))
	for i, c := range columns {
		colNames[i] = c.Name()
	}
	return
}

func (e *ExternalTableEngine) initBackupExecutor(key string, stagingTable *executor.TableExpression) (backupExec executor.Executor, err error) {
	var backupTable *executor.TableExpression
	backupTable, err = e.prepareBackupTable(key, stagingTable)
	if err != nil {
		return
	}
	backupTableName := GetBackupTableName(key)
	found := e.findExpressionErrorColumn(backupTableName)
	if found {
		// AutoRecover is enabled before, we can't continue because gpss_expression_error
		// will not be populated here.
		err = errors.New(ErrRecoverDisabled)
		return
	}

	found = e.findTimeStampColumn(backupTableName)
	if !found {
		_, err = e.alterTimestampColumn(backupTable)
		if err != nil {
			return
		}
	}

	mapping := e.mappingColumnForBackup(e.externalTable.Desc.DestSchema, backupTableName)
	// AutoRecover not enabled, simply save all rows to backup table
	return executor.NewInsertExecutor(backupTable, stagingTable, mapping, "")
}

func (e *ExternalTableEngine) initBackupExecutorForRecovery(columnMapping executor.Mapping, key string, stagingTable *executor.TableExpression) (backupExec executor.Executor, err error) {
	version, err := e.conn.GetGPDBVersion()
	if err != nil {
		return
	}
	// AutoRecover enabled. Save all rows to backup table and use a UDF
	// to test for expression error.
	var backupTable *executor.TableExpression
	backupTable, err = e.prepareBackupTable(key, stagingTable)
	if err != nil {
		return
	}
	// Create a UDF to test whether the expressions can be executed without error.
	transformTest := executor.SimpleExpression("gpss_expr_test_" + key)
	createudf := executor.CreateExpressionTestUDF(transformTest, stagingTable, columnMapping, int(version.Major))
	_, err = e.conn.Exec(createudf)
	if err != nil {
		return
	}
	metaSchema := e.externalTable.Desc.DestSchema
	udf := executor.NewTableExpression(metaSchema, transformTest.String())
	backupTableName := GetBackupTableName(key)

	var dataColumnNames []string
	dataColumnNames, err = e.getColumnNames(metaSchema, e.externalTable.Desc.DestTable)
	if err != nil {
		return
	}

	var backupColumnNames []string
	backupColumnNames, err = e.getColumnNames(metaSchema, backupTableName)
	if err != nil {
		return
	}

	found := e.findExpressionErrorColumn(backupTableName)
	if found {
		// gpss_expression_error column exists in backup table, no need to update
		// previously saved data.

		_, _ = e.addTimeStampColumn(backupColumnNames, backupTable)

		return executor.NewBackupExecutor(backupTable, stagingTable, udf, dataColumnNames)
	} else {
		// gpss_expression_error column is missing and added just now, we need to
		// update previously saved failed batch data.

		// Backup table created by previous save failing batch feature.
		// So gpss_expression_error is missing.

		auxColumn := executor.NewColumnExpression(EXPRESSION_ERROR_COLUMN, "text")

		alterQuery := executor.NewAddColumnQuery(backupTable, auxColumn)
		_, _ = e.addTimeStampColumn(backupColumnNames, backupTable)

		_, err = e.conn.Exec(alterQuery.Construct())
		if err != nil {
			return
		}

		updateExe := executor.UpdateBackupHistory(backupTable, stagingTable, udf,
			EXPRESSION_ERROR_COLUMN, dataColumnNames)

		updateSql := updateExe.Construct()

		_, err = e.conn.Exec(updateSql)
		if err != nil {
			return
		}

		return executor.NewBackupExecutor(backupTable, stagingTable, udf, dataColumnNames)

		// return executor.NewBackupUpdateExecutor(backupTable, stagingTable, udf, EXPRESSION_ERROR_COLUMN, backupColumnNames)
	}
}

func (e *ExternalTableEngine) initRecoveryExecutor(key string, stagingTable *executor.TableExpression) (exec executor.Executor, err error) {
	var columnNames []string
	metaSchema := e.externalTable.Desc.DestSchema
	columnNames, err = e.getColumnNames(metaSchema, e.externalTable.Desc.DestTable)
	if err != nil {
		return
	}
	columnExprs := executor.ToSimpleExprs(columnNames)
	validCondition := executor.SimpleExpression("gpss_expression_error is null")
	var backupTable *executor.TableExpression
	backupTable, err = e.prepareBackupTable(key, stagingTable)
	if err != nil {
		return
	}
	return executor.NewRecoveryExecutor(stagingTable, backupTable, columnExprs, validCondition)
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
	input := container.GetInput()
	output := container.GetOutput()
	metadata := container.GetMetadata()
	inputColumns := format.GetColumns()
	e.config.ExtTableConfig.Encoding = input.Encoding
	e.config.ExtTableConfig.ErrorLimit = input.ErrorLimit.String()
	metaSchema := metadata.Schema
	if metaSchema == "" {
		metaSchema = output.Schema
	}
	e.externalTable, err = PrepareExtTable(conn, metaSchema, format, output, e.config)
	if err != nil {
		return
	}
	extTable := executor.NewTableExpression(metaSchema, e.externalTable.Desc.DestTable)

	var srcTable *executor.TableExpression
	var stagingTable *executor.TableExpression
	if e.config.Staging || e.config.MultiOutputs {
		stagingTable, err = e.initStagingExecutor(extTable)
		if err != nil {
			return
		}
		e.stagingTableName = stagingTable
		e.stagingExec, _ = executor.NewInsertExecutor(stagingTable, extTable, nil, "")
		e.truncateExec = executor.NewSimpleExecutor(executor.NewTruncateQuery(stagingTable))
		srcTable = stagingTable
	} else {
		srcTable = extTable
	}

	outputs := container.GetOutputs()
	for i, output := range outputs {
		key := container.GetConfigKeyByID(i)
		columnMapping, err1 := e.generateColumnList(inputColumns, output)
		if err1 != nil {
			return err1
		}
		var exec executor.Executor
		table := db.GetQuotedSchemaTable(output.Schema, output.Table)
		if e.config.Staging {
			if !e.config.AutoRecover {
				exec, err = e.initBackupExecutor(key, stagingTable)
				if err != nil {
					return
				}
				e.backupExecs[table] = exec
			} else {
				var tempStagingTable *executor.TableExpression
				var tempStagingExec, tempTruncateExec executor.Executor
				tempStagingTable, err = e.initStagingExecutor(stagingTable)
				if err != nil {
					return
				}
				tempStagingExec, err = executor.NewInsertExecutor(tempStagingTable, stagingTable, nil, "")
				tempTruncateExec = executor.NewSimpleExecutor(executor.NewTruncateQuery(tempStagingTable))

				if err != nil {
					return
				}
				exec, err = e.initBackupExecutorForRecovery(columnMapping, key, tempStagingTable)
				if err != nil {
					return
				}
				e.backupExecs[table] = exec
				// After backup, recover the "clean" rows from backup table. Leave "dirty" rows.
				exec, err = e.initRecoveryExecutor(key, tempStagingTable)
				if err != nil {
					return err
				}
				recoveryExec := recoveryExecutor{
					tempStagingExec:  tempStagingExec,
					recoveryExec:     exec,
					tempTruncateExec: tempTruncateExec,
				}
				e.recoveryExecs[table] = recoveryExec
				srcTable = tempStagingTable
			}
		}
		targetTable := executor.NewTableExpression(output.Schema, output.Table)
		switch output.Mode {
		case shared.ModeInsert:
			exec, err = executor.NewInsertExecutor(targetTable, srcTable, columnMapping, input.Filter)
		case shared.ModeUpdate:
			exec, err = executor.NewUpdateExecutor(conn, targetTable, srcTable, output.MatchColumns, output.UpdateColumns, output.OrderColumns,
				columnMapping, output.UpdateCondition, input.Filter)
		case shared.ModeMerge:
			exec, err = executor.NewMergeExecutor(conn, targetTable, srcTable, output.MatchColumns, output.UpdateColumns, output.OrderColumns,
				columnMapping, output.UpdateCondition, output.DeleteCondition, input.Filter)
		default:
			return fmt.Errorf("Invalid mode: %v", output.Mode)
		}
		if err != nil {
			return
		}
		e.tableExecs[table] = &execStatus{
			exec:    exec,
			enabled: true,
		}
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

	if e.config.Staging || e.config.MultiOutputs {
		err = e.stagingExec.Check(e.conn)
		if err != nil {
			return err
		}
	}
	for table, es := range e.tableExecs {
		if !es.enabled {
			continue
		}
		exec := es.exec
		err = exec.Check(e.conn)
		if err != nil {
			return err
		}
		if e.config.Staging {
			err = e.backupExecs[table].Check(e.conn)
			if err != nil {
				return err
			}
			if e.config.AutoRecover {
				re := e.recoveryExecs[table]
				err = re.tempStagingExec.Check(e.conn)
				if err != nil {
					return err
				}
				err = re.recoveryExec.Check(e.conn)
				if err != nil {
					return err
				}
				err = re.tempTruncateExec.Check(e.conn)
				if err != nil {
					return err
				}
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

func (e *ExternalTableEngine) generateColumnList(inputColumns []shared.Column,
	output *shared.ConfigOutput) (columnMapping executor.Mapping, err error) {
	columnMapping = ParseColumnList(inputColumns, output)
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

func (e *ExternalTableEngine) alterTimestampColumn(backupTable *executor.TableExpression) (sql string, err error) {
	timeColumn := executor.NewColumnExpression(TIMESTAMP_COLUMN, "text")
	alterQuery := executor.NewAddColumnQuery(backupTable, timeColumn)
	sql = alterQuery.Construct()
	_, err = e.conn.Exec(sql)
	return sql, err
}

type LogicalErrorRedirected struct {
	err error
}

func (r *LogicalErrorRedirected) Error() string {
	return r.err.Error()
}

// ResetExecs resets executor status by target table list
func (e *ExternalTableEngine) ResetExecs(targets []string) (err error) {
	// offsets are aligned, enable all executors
	if len(targets) == 0 {
		for _, es := range e.tableExecs {
			es.enabled = true
		}
		return
	}
	// not aligned, disable all executors then enable by targets
	for _, es := range e.tableExecs {
		es.enabled = false
	}
	if len(targets) > 0 && len(e.tableExecs) > 0 {
		for _, table := range targets {
			es, ok := e.tableExecs[table]
			if !ok {
				return errors.New(fmt.Sprintf("table %s is not in targets", table))
			}
			es.enabled = true
		}
	}
	return
}

// Execute executes sql and returns affected row number
func (e *ExternalTableEngine) Execute() (affected map[string]int64, err error) {
	affected = make(map[string]int64)
	if e.config.Staging || e.config.MultiOutputs {
		_, err = e.stagingExec.Exec(e.conn)
		if err != nil {
			return
		}
		defer func() {
			_, err1 := e.truncateExec.Exec(e.conn)
			if err1 != nil {
				gpss.Glogger.Warn("Truncate failed: %v+", err1)
			}
		}()

		if e.config.Staging && e.config.AutoRecover {
			for table := range e.tableExecs {
				_, err = e.recoveryExecs[table].tempStagingExec.Exec(e.conn)
				if err != nil {
					err = util.ErrWrap(err, "prepare temp staging table failed")
					return
				}
			}
			defer func() {
				for table := range e.tableExecs {
					_, err1 := e.recoveryExecs[table].tempTruncateExec.Exec(e.conn)
					if err1 != nil {
						gpss.Glogger.Warn("Truncate failed: %v+", err1)
					}
				}
			}()
		}
	}

	var result sql.Result
	for table, es := range e.tableExecs {
		if !es.enabled {
			continue
		}
		exec := es.exec
		if e.config.Staging {
			// Open a SAVEPOINT to avoid termination of transaction due to error
			_, err = e.conn.Exec("SAVEPOINT stage")
			if err != nil {
				return
			}
		}
		result, err = exec.Exec(e.conn)
		if err != nil || e.config.IncludeErrorProcessInDryRun {
			if e.config.Staging && (shouldRedirect(err) || e.config.IncludeErrorProcessInDryRun) {
				originalError := err
				_, err = e.conn.Exec("ROLLBACK TO SAVEPOINT stage")
				if err != nil {
					return
				}
				// Redirect all data from staging table to backup table.
				// Test for expression error for each row if auto recovery is enabled.
				result, err = e.backupExecs[table].Exec(e.conn)
				if err != nil {
					return
				}
				batchSize, _ := result.RowsAffected()

				if e.config.AutoRecover {
					// Load valid data into staging table again, leave error data in backup table.
					_, err = e.recoveryExecs[table].recoveryExec.Exec(e.conn)
					if err != nil {
						err = util.ErrWrap(err, "auto recover failed")
						return
					}
					// After recovery, staging table contains only valid data.
					// Do executor again.
					result, err = exec.Exec(e.conn)
					if err != nil {
						err = util.ErrWrap(err, "auto recover failed")
						return
					}
					rowsAffected, _ := result.RowsAffected()
					affected[table] = rowsAffected

					if e.config.ExtTableConfig.JobInfo != nil {
						gpss.Glogger.Infof("Trigger recovery, JobName=%s, TableName=%s, BatchSize=%d, RecoverNum=%d", e.config.ExtTableConfig.JobInfo.GetInfo().Name, table, batchSize, rowsAffected)
					}
				}
				if !e.config.IncludeErrorProcessInDryRun {
					err = &LogicalErrorRedirected{err: originalError}
				}
				// continue to handle other targets
				continue
			}
			return
		}
		rowsAffected, _ := result.RowsAffected()
		affected[table] = rowsAffected
	}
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
	//if !e.config.Reuse && e.conn != nil && e.externalTable != nil {
	//	return exttable.DropExternalTable(e.externalTable.QuotedTableName, e.conn)
	//}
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

func (e *ExternalTableEngine) mappingColumnForBackup(schema, name string) (mapping map[string]string) {
	columns, err := e.getColumnNames(schema, name)
	if err != nil {
		return nil
	}

	mapping = make(map[string]string, len(columns))
	for _, col := range columns {
		mapping[col] = col
	}
	mapping[TIMESTAMP_COLUMN] = "now()"

	return mapping
}

func (e *ExternalTableEngine) addTimeStampColumn(backupColumns []string, backupTable *executor.TableExpression) (string, error) {
	found := false
	for _, c := range backupColumns {
		if c == TIMESTAMP_COLUMN {
			found = true
			break
		}
	}

	if found {
		return "", nil
	}

	return e.alterTimestampColumn(backupTable)
}
