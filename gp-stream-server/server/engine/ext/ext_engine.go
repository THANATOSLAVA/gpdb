package ext

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/blang/semver"
	"github.com/pivotal/gp-stream-server/services"

	"github.com/pivotal/gp-stream-server/server/engine"

	"github.com/greenplum-db/pq"
	"github.com/pivotal/gp-stream-server/server/engine/executor"
	"github.com/pivotal/gp-stream-server/version"

	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	"github.com/pivotal/gp-stream-server/server/format"
	"github.com/pivotal/gp-stream-server/utils/db"
	"github.com/pivotal/gp-stream-server/utils/exttable"
	"github.com/pivotal/gp-stream-server/utils/util"
	"github.com/pkg/errors"
)

var _ engine.LoadEngine = (*ExternalTableEngine)(nil)

const (
	ErrMsgIllegalGPSSVersion   = "gpss version %s is illegal"
	ErrMsgGpfmtTooOld          = "Formatter check failed: the version of gpss extension version is too old. Please run 'drop extension gpss;' to reload the extension."
	ErrMsgGpfmtVersionError    = "Formatter check failed: formatter version error '%s'. Consider to run 'drop extension gpss;' to reload the extension."
	ErrMsgGpfmtVersionNotMatch = "Formatter check failed: gpss version '%s' doesn't match formatter version '%s'. Consider to run 'drop extension gpss;' to reload the extension."
	ErrMsgGpdfTooOld           = "Formatter check failed: the version of dataflow extension version is too old. Please run 'drop extension dataflow;' to reload the extension."
	ErrMsgGpdfVersionError     = "Formatter check failed: formatter version error '%s'. Consider to run 'drop extension dataflow;' to reload the extension."
	ErrMsgGpdfVersionNotMatch  = "Formatter check failed: gpss version '%s' doesn't match formatter version '%s'. Consider to run 'drop extension dataflow;' to reload the extension."
	ErrRecoverDisabled         = "Recover failing batch is enabled before. Please either drop backup table or enable recover failing batch option."
	ErrInvalidMode             = "invalid output mode: %v"
	ErrFunctionNotExists       = "function not exists: %s"
)

const (
	TimestampColumn       = "gpss_save_timestamp"
	ExpressionErrorColumn = "gpss_expression_error"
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
	services.JobLogger

	conn          db.GPDBConnection
	config        *ExternalTableEngineConfig
	externalTable *exttable.GpfdistExtTable

	stagingExec   executor.Executor
	backupExecs   map[string]executor.Executor // target table to backup executor
	recoveryExecs map[string]recoveryExecutor  // target table to recovery executor

	truncateExec executor.Executor

	stagingTableName *db.TableExpression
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

func (e *ExternalTableEngine) initStagingExecutor(extTable *db.TableExpression) (*db.TableExpression, error) {
	// External table -> Staging table, without expression.
	stagingTable := db.NewTempTableExpression()
	stagingTableQuery := db.NewCreateTableLikeQuery(stagingTable, extTable, true)
	_, err := e.conn.ExecSQLQuery(stagingTableQuery)
	return stagingTable, err
}

func (e *ExternalTableEngine) prepareBackupTable(key string, stagingTable *db.TableExpression) (backupTable *db.TableExpression, err error) {
	// Prepare backup table to store dirty data
	backupTableName := GetBackupTableName(key)
	var exist bool
	metaSchema := e.externalTable.Desc.DestSchema
	exist, err = e.conn.CheckTableExist(metaSchema, backupTableName)
	if err != nil {
		return
	}

	backupTable = db.NewTableExpression(metaSchema, backupTableName)
	if !exist {
		backupTableQuery := db.NewCreateTableLikeQuery(backupTable, stagingTable, false)
		if _, err = e.conn.ExecSQLQuery(backupTableQuery); err != nil {
			return
		}
	}
	return
}

func (e *ExternalTableEngine) findColumn(tableName, columnName string) bool {
	if columns, err := e.conn.DescribeTable(e.externalTable.Desc.DestSchema, tableName); err != nil {
		return false
	} else {
		for _, c := range columns {
			if c.Name() == columnName {
				return true
			}
		}
		return false
	}
}

func (e *ExternalTableEngine) getColumnNames(schema, table string) (colNames []string, err error) {
	var columns []db.ColumnType
	if columns, err = e.conn.DescribeTable(schema, table); err != nil {
		return
	}
	colNames = make([]string, len(columns))
	for i, c := range columns {
		colNames[i] = c.Name()
	}
	return
}

func (e *ExternalTableEngine) initBackupExecutor(tableSuffix string, stagingTable *db.TableExpression) (backupExec executor.Executor, err error) {
	var backupTable *db.TableExpression
	if backupTable, err = e.prepareBackupTable(tableSuffix, stagingTable); err != nil {
		return
	}
	backupTableName := GetBackupTableName(tableSuffix)
	if e.findColumn(backupTableName, ExpressionErrorColumn) {
		// AutoRecover is enabled before, we can't continue because gpss_expression_error
		// will not be populated here.
		err = errors.New(ErrRecoverDisabled)
		return
	}

	if !e.findColumn(backupTableName, TimestampColumn) {
		if _, err = e.alterTimestampColumn(backupTable); err != nil {
			return
		}
	}
	mapping := e.createMappingForBackup(e.externalTable.Desc.DestSchema, backupTableName)
	// AutoRecover not enabled, simply save all rows to backup table
	return executor.NewInsertExecutor(backupTable, stagingTable, mapping, "", ""), nil
}

func (e *ExternalTableEngine) initBackupExecutorForRecovery(columnMapping executor.Mapping, key string, stagingTable *db.TableExpression) (backupExec executor.Executor, err error) {
	majorVersion := 0
	if version, err := e.conn.GetGPDBVersion(); err != nil {
		return nil, err
	} else {
		majorVersion = int(version.Major)
	}

	// AutoRecover enabled. Save all rows to the backup table and use a UDF
	// to test for expression error.
	var backupTable *db.TableExpression
	backupTable, err = e.prepareBackupTable(key, stagingTable)
	if err != nil {
		return
	}
	// Create a UDF to test whether the expressions can be executed without error.
	transformTest := db.SimpleExpression("gpss_expr_test_" + key)
	// DestSchema in externalTable.Desc is the meta/work schema in config file
	metaSchema := e.externalTable.Desc.DestSchema
	udf := db.NewTableExpression(metaSchema, transformTest.String())
	createudf := executor.CreateExpressionTestUDF(udf, stagingTable, columnMapping, majorVersion)
	if _, err = e.conn.Exec(createudf); err != nil {
		return
	}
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

	if e.findColumn(backupTableName, ExpressionErrorColumn) {
		// gpss_expression_error column exists in backup table, no need to update
		// previously saved data.
		_, _ = e.addTimeStampColumn(backupColumnNames, backupTable)
		return executor.NewBackupExecutor(backupTable, stagingTable, udf, dataColumnNames)
	} else {
		// gpss_expression_error column is missing and added just now, we need to
		// update previously saved failed batch data.

		// Backup table created by previous save failing batch feature.
		// So gpss_expression_error is missing.

		auxColumn := db.NewColumnExpression(ExpressionErrorColumn, "text")

		alterQuery := db.NewAddColumnQuery(backupTable, auxColumn)
		_, _ = e.addTimeStampColumn(backupColumnNames, backupTable)

		if _, err = e.conn.ExecSQLQuery(alterQuery); err != nil {
			return
		}

		updateExe := executor.UpdateBackupHistory(backupTable, stagingTable, udf,
			ExpressionErrorColumn, dataColumnNames)
		if _, err = e.conn.ExecSQLQuery(updateExe); err != nil {
			return
		}
		return executor.NewBackupExecutor(backupTable, stagingTable, udf, dataColumnNames)
	}
}

func (e *ExternalTableEngine) initRecoveryExecutor(key string, stagingTable *db.TableExpression) (exec executor.Executor, err error) {
	var columnNames []string
	metaSchema := e.externalTable.Desc.DestSchema
	columnNames, err = e.getColumnNames(metaSchema, e.externalTable.Desc.DestTable)
	if err != nil {
		return
	}
	columnExprs := db.ToSimpleExprs(columnNames)
	validCondition := db.SimpleExpression("gpss_expression_error is null")
	var backupTable *db.TableExpression
	backupTable, err = e.prepareBackupTable(key, stagingTable)
	if err != nil {
		return
	}
	return executor.NewRecoveryExecutor(stagingTable, backupTable, columnExprs, validCondition)
}

// Init creates a ExternalTableEngine executor implementation of LoadEngine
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
func (e *ExternalTableEngine) Init(container shared.ConfigCommonContainer, format format.Container) (err error) {
	conn := e.conn
	input := container.GetForeignInput()
	e.config.ExtTableConfig.Encoding = input.Encoding
	e.config.ExtTableConfig.ErrorLimit = input.ErrorLimit.String()

	output := container.GetGreenplumOutput()
	workSchema := container.GetMetadata().Schema
	if workSchema == "" {
		workSchema = output.Schema
	}

	// prepare external table, if we need to stage external table, then stage it
	if e.externalTable, err = PrepareExternalTable(e.NewContextWithLogger(context.Background()), conn, workSchema, format, output, e.config); err != nil {
		return
	}
	externalTableName := e.externalTable.Desc.DestTable
	sourceTable := db.NewTableExpression(workSchema, externalTableName)
	if e.needStageExternalTable() {
		if sourceTable, err = e.stageExternalTable(sourceTable); err != nil {
			return
		}
	}

	outputs := container.GetGreenplumOutputs()
	for i, output := range outputs {
		// check if transformer udf exists
		if output.Transformer != nil {
			if err = e.checkTransformFunctionExists(workSchema, output.Transformer.Transform); err != nil {
				return
			}
		}
		if mapping, err := e.createMapping(workSchema, format.GetColumns(), output); err != nil {
			return err
		} else {
			tableSuffix := container.GetConfigKeyByID(i)
			if err = e.initExecForOutput(tableSuffix, mapping, output, sourceTable, input.Filter, output.Filter); err != nil {
				return err
			}
		}
	}
	return
}

// initExecForOutput inits execs for single output
func (e *ExternalTableEngine) initExecForOutput(tableSuffix string, mapping executor.Mapping, output *shared.ConfigGreenplumOutput, sourceTable *db.TableExpression, filter string, outputFilter string) (err error) {
	targetTableName := db.GetQuotedSchemaTable(output.Schema, output.Table)
	targetTable := db.NewTableExpression(output.Schema, output.Table)
	if e.config.Staging {
		if e.config.AutoRecover {
			if sourceTable, err = e.initRecovery(tableSuffix, sourceTable, targetTableName, mapping); err != nil {
				return
			}
		} else {
			if backupExec, err := e.initBackupExecutor(tableSuffix, sourceTable); err != nil {
				return err
			} else {
				e.backupExecs[targetTableName] = backupExec
			}
		}
	}

	var exec executor.Executor
	if custom := output.Custom; custom != nil {
		exec, err = executor.NewCustomExecutor(targetTable, sourceTable, custom.SQL, custom.Columns)
	} else {
		switch output.Mode {
		case shared.ModeInsert:
			exec = executor.NewInsertExecutor(targetTable, sourceTable, mapping, filter, outputFilter)
		case shared.ModeUpdate:
			exec, err = executor.NewUpdateExecutor(e.conn, targetTable, sourceTable, mapping, filter, outputFilter,
				output.MatchColumns, output.UpdateColumns, output.OrderColumns, output.UpdateCondition)
		case shared.ModeMerge:
			exec, err = executor.NewMergeExecutor(e.conn, targetTable, sourceTable, mapping, filter, outputFilter,
				output.MatchColumns, output.UpdateColumns, output.OrderColumns, output.UpdateCondition, output.DeleteCondition)
		default:
			return fmt.Errorf(ErrInvalidMode, output.Mode)
		}
	}
	if err != nil {
		return
	}
	e.tableExecs[targetTableName] = &execStatus{exec: exec, enabled: true}
	return
}

// needStageExternalTable return true if current load engine need stage table
func (e *ExternalTableEngine) needStageExternalTable() bool {
	return e.config.Staging || e.config.MultiOutputs
}

// stageExternalTable initialize staging and truncate executor for staging
func (e *ExternalTableEngine) stageExternalTable(externalTable *db.TableExpression) (*db.TableExpression, error) {
	if stagingTable, err := e.initStagingExecutor(externalTable); err != nil {
		return nil, err
	} else {
		e.stagingTableName = stagingTable
		e.stagingExec = executor.NewInsertExecutor(stagingTable, externalTable, nil, "", "")
		e.truncateExec = executor.NewSimpleExecutor(db.NewTruncateQuery(stagingTable))
		return stagingTable, nil
	}
}

func (e *ExternalTableEngine) initRecovery(tableSuffix string, sourceTable *db.TableExpression,
	targetTableName string, mapping executor.Mapping) (stageTable *db.TableExpression, err error) {
	if stageTable, err = e.initStagingExecutor(sourceTable); err != nil {
		return nil, err
	}
	stagingExec := executor.NewInsertExecutor(stageTable, sourceTable, nil, "", "")
	truncateExec := executor.NewSimpleExecutor(db.NewTruncateQuery(stageTable))

	if backupExec, err := e.initBackupExecutorForRecovery(mapping, tableSuffix, stageTable); err != nil {
		return nil, err
	} else {
		e.backupExecs[targetTableName] = backupExec
	}

	// After backup, recover the "clean" rows from backup table. Leave "dirty" rows.
	if recoveryExec, err := e.initRecoveryExecutor(tableSuffix, stageTable); err != nil {
		return nil, err
	} else {
		e.recoveryExecs[targetTableName] = recoveryExecutor{
			tempStagingExec:  stagingExec,
			recoveryExec:     recoveryExec,
			tempTruncateExec: truncateExec,
		}
	}
	return stageTable, nil
}

// checkTransformFunctionExists checks if transform function exists
func (e *ExternalTableEngine) checkTransformFunctionExists(schema, function string) error {
	if exists, err := e.conn.CheckFunctionExist(schema, function, "anyelement", "json"); err != nil {
		return err
	} else {
		if !exists {
			return fmt.Errorf(ErrFunctionNotExists, fmt.Sprintf("%s.%s(anyelement,json)", schema, function))
		}
		return nil
	}
}

// Check performs sanity check before real run using EXPLAIN query.
func (e *ExternalTableEngine) Check() error {
	var (
		conn   = e.conn
		config = e.config
		err    error
	)
	if err = e.CheckVersion(); err != nil {
		return err
	}
	if config.Staging || config.MultiOutputs {
		if err = e.stagingExec.Check(conn); err != nil {
			return err
		}
	}
	for table, es := range e.tableExecs {
		if !es.enabled {
			continue
		}
		exec := es.exec
		if err = exec.Check(conn); err != nil {
			return err
		}
		if config.Staging {
			if err = e.backupExecs[table].Check(conn); err != nil {
				return err
			}
			if config.AutoRecover {
				re := e.recoveryExecs[table]
				if err = re.tempStagingExec.Check(conn); err != nil {
					return err
				}
				if err = re.recoveryExec.Check(conn); err != nil {
					return err
				}
				if err = re.tempTruncateExec.Check(conn); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// CheckVersion will check gpss version and extension(formatter,dataflow) versions
func (e *ExternalTableEngine) CheckVersion() error {
	var (
		formatterVersionString string
		formatterVersion       semver.Version
		dataflowVersionString  string
		dataflowVersion        semver.Version
		gpssVersionString      = version.GetBuildTag()
		gpssVersion            semver.Version
		conn                   = e.conn
		err                    error
	)
	e.Debugf("gpss version: %v", gpssVersionString)
	if formatterVersionString, err = conn.GetGpfmtVersion(); err != nil {
		return util.ErrWrapf(err, ErrMsgGpfmtTooOld)
	}
	if arr := strings.Split(formatterVersionString, "-"); len(arr) == 0 {
		return fmt.Errorf(ErrMsgGpfmtVersionError, formatterVersionString)
	} else {
		e.Debugf("fmt version: %v", arr)
		formatterVersionString = arr[0]
	}

	if dataflowVersionString, err = conn.GetDataflowVersion(); err != nil {
		return util.ErrWrapf(err, ErrMsgGpdfTooOld)
	}
	if arr := strings.Split(dataflowVersionString, "-"); len(arr) == 0 {
		return fmt.Errorf(ErrMsgGpdfVersionError, dataflowVersionString)
	} else {
		e.Debugf("df version: %v", arr)
		dataflowVersionString = arr[0]
	}

	// if versions are same, return success directly and don't check if they are valid numbers,
	// because if the versions are all "None", it is legal too.
	if gpssVersionString == formatterVersionString && gpssVersionString == dataflowVersionString {
		return nil
	}

	if gpssVersion, err = semver.Make(gpssVersionString); err != nil {
		return fmt.Errorf(ErrMsgIllegalGPSSVersion, gpssVersion)
	}

	if formatterVersion, err = semver.Make(formatterVersionString); err != nil {
		return fmt.Errorf(ErrMsgGpfmtVersionError, formatterVersionString)
	}
	if !versionsCompatible(gpssVersion, formatterVersion) {
		return fmt.Errorf(ErrMsgGpfmtVersionNotMatch, gpssVersionString, formatterVersionString)
	}

	if dataflowVersion, err = semver.Make(dataflowVersionString); err != nil {
		return fmt.Errorf(ErrMsgGpdfVersionError, dataflowVersionString)
	}
	if !versionsCompatible(gpssVersion, dataflowVersion) {
		return fmt.Errorf(ErrMsgGpdfVersionNotMatch, gpssVersionString, dataflowVersionString)
	}
	return nil
}

// versionsCompatible return true if gpssVersion and extensionVersion are compatible
// gpssVersion and extensionVersion are compatible if:
// 1. gpssVersion and extensionVersion have same major and minor version
// 2. gpssVersion is older than extensionVersion
func versionsCompatible(gpssVersion, extensionVersion semver.Version) bool {
	if gpssVersion.Major == extensionVersion.Major && gpssVersion.Minor == extensionVersion.Minor {
		return true
	}
	if gpssVersion.LTE(extensionVersion) {
		return true
	}
	return false
}

// PrepareExternalTable creates external table needed for the engine, performs recreate
// and reuse if possible.
func PrepareExternalTable(ctx context.Context, conn db.GPDBConnection, schema string,
	fc format.Container, output *shared.ConfigGreenplumOutput,
	config *ExternalTableEngineConfig) (*exttable.GpfdistExtTable, error) {

	desc := exttable.NewGpfdistExtTableDesc()
	desc.SetWritable(false)
	desc.SetSourceSchema(output.Schema).SetSourceTable(output.Table)
	desc.SetDestSchema(schema)
	desc.SetColumns(fc.GetColumns())
	desc.SetFormat(fc.GetFormat()).SetOption(format.GetFormatOptions(fc))
	desc.SetConfig(config.ExtTableConfig)

	if err := desc.DecideDestSchemaAndTable(schema, !config.Reuse); err != nil {
		return nil, err
	}
	return exttable.CreateExtTable(ctx, desc, conn, config.Reuse)
}

// createMapping creates a mapping according to mapping/transformer config
func (e *ExternalTableEngine) createMapping(schema string, inputColumns []shared.Column, output *shared.ConfigGreenplumOutput) (executor.Mapping, error) {
	var (
		mapping            executor.Mapping
		targetTableColumns []string
		err                error

		appendColumns = func(mapping executor.Mapping, columns []string) {
			for _, column := range columns {
				mapping.AddMapping(column, column)
			}
		}
	)

	if targetTableColumns, err = e.getColumnNames(output.Schema, output.Table); err != nil {
		return nil, err
	}

	if len(output.Mapping) == 0 && output.Transformer == nil {
		mapping = executor.NewSimpleExpressionMapping()
		if len(inputColumns) == 0 {
			appendColumns(mapping, targetTableColumns)
			return mapping, nil
		}
		for _, column := range inputColumns {
			if column.Name != shared.KeywordIgnored {
				mapping.AddMapping(column.Name, column.Name)
			}
		}
		return mapping, nil
	}

	if mapping, err = executor.CreateMapping(e.conn, schema, output.Mapping, output.Transformer); err != nil {
		return nil, err
	}

	appendColumns(mapping, output.MatchColumns)
	appendColumns(mapping, output.UpdateColumns)

	set := make(map[string]struct{})
	for _, column := range targetTableColumns {
		set[strings.ToLower(column)] = struct{}{}
	}
	for _, orderExpression := range output.OrderColumns {
		if _, ok := set[strings.ToLower(orderExpression)]; ok {
			// orderExpression is just a column, e.g. order by j
			// there is a real target column mapping the orderExpression
			mapping.AddMapping(orderExpression, orderExpression)
		} else {
			// orderExpression is an expression, e.g. order by (j->>'offset')::int
			// there is not a real target column mapping the orderExpression
			mapping.AddMapping("", orderExpression)
		}
	}
	return mapping, nil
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
	e.Debug(sql)
	err = e.conn.Get(&rowsRejected, sql)
	err = util.ErrWrap(err, "Fail to get rejected count")
	return
}

func shouldRedirect(err error) bool {
	_, ok := err.(*pq.Error)
	return ok
}

func (e *ExternalTableEngine) alterTimestampColumn(table *db.TableExpression) (sql string, err error) {
	query := db.NewAddColumnQuery(table, db.NewColumnExpression(TimestampColumn, "text"))
	_, err = e.conn.ExecSQLQuery(query)
	return query.Construct(), err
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
	if e.needStageExternalTable() {
		if _, err = e.stagingExec.Exec(e.conn); err != nil {
			return
		}
		defer func() {
			if _, err1 := e.truncateExec.Exec(e.conn); err1 != nil {
				e.Warnf("Truncate failed: %v+", err1)
			}
		}()

		if e.config.Staging && e.config.AutoRecover {
			for table := range e.tableExecs {
				if _, err = e.recoveryExecs[table].tempStagingExec.Exec(e.conn); err != nil {
					err = util.ErrWrap(err, "prepare temp staging table failed")
					return
				}
			}
			defer func() {
				for table := range e.tableExecs {
					if _, err1 := e.recoveryExecs[table].tempTruncateExec.Exec(e.conn); err1 != nil {
						e.Warnf("Truncate failed: %v+", err1)
					}
				}
			}()
		}
	}

	savepoint := db.NewSavepointQuery("stage")
	rollback := savepoint.Rollback()

	var result sql.Result
	for table, es := range e.tableExecs {
		if !es.enabled {
			continue
		}
		exec := es.exec
		if e.config.Staging {
			// Open a SAVEPOINT to avoid termination of transaction due to error
			if _, err = e.conn.ExecSQLQuery(savepoint); err != nil {
				return
			}
		}
		result, err = exec.Exec(e.conn)
		if err != nil || e.config.IncludeErrorProcessInDryRun {
			if e.config.Staging && (shouldRedirect(err) || e.config.IncludeErrorProcessInDryRun) {
				originalError := err
				if _, err = e.conn.ExecSQLQuery(rollback); err != nil {
					return
				}
				// Redirect all data from staging table to backup table.
				// Test for expression error for each row if auto recovery is enabled.
				if result, err = e.backupExecs[table].Exec(e.conn); err != nil {
					return
				}
				batchSize, _ := result.RowsAffected()

				if e.config.AutoRecover {
					// Load valid data into staging table again, leave error data in backup table.
					if _, err = e.recoveryExecs[table].recoveryExec.Exec(e.conn); err != nil {
						err = util.ErrWrap(err, "auto recover failed")
						return
					}
					// After recovery, staging table contains only valid data.
					// Do executor again.
					if result, err = exec.Exec(e.conn); err != nil {
						err = util.ErrWrap(err, "auto recover failed")
						return
					}
					rowsAffected, _ := result.RowsAffected()
					affected[table] = rowsAffected

					if e.config.ExtTableConfig.JobInfo != nil {
						e.Infof("Trigger recovery, JobName=%s, TableName=%s, BatchSize=%d, RecoverNum=%d",
							e.config.ExtTableConfig.JobInfo.GetInfo().Name, table, batchSize, rowsAffected)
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

// GetErrorLogSQL returns sql statement to query the logged errors for this external
// table.
func (e *ExternalTableEngine) GetErrorLogSQL(startTime, endTime string) string {
	funcName := ""
	if e.externalTable.PersistentLog {
		funcName = "gp_read_persistent_error_log"
	} else {
		funcName = "gp_read_error_log"
	}
	sql := fmt.Sprintf(`SELECT cmdtime, errmsg, COALESCE(rawdata, encode(rawbytes, 'escape')) AS rawdata FROM %s('%s')`,
		funcName, e.externalTable.QuotedTableName)
	if startTime != "" {
		sql += fmt.Sprintf(` WHERE cmdtime >= '%v'`, startTime)
		if endTime != "" {
			sql += fmt.Sprintf(` AND cmdtime <= '%v'`, endTime)
		}
	}
	return sql
}

// GetExtTable returns the external table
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

func (e *ExternalTableEngine) createMappingForBackup(schema, name string) executor.Mapping {
	var (
		columns []string
		mapping *executor.SimpleExpressionMapping
		err     error
	)
	if columns, err = e.getColumnNames(schema, name); err != nil {
		return nil
	}
	mapping = executor.NewSimpleExpressionMapping()
	mapping.AddMapping(TimestampColumn, "now()")
	mapping.Append(columns)
	return mapping
}

func (e *ExternalTableEngine) addTimeStampColumn(backupColumns []string, backupTable *db.TableExpression) (string, error) {
	for _, c := range backupColumns {
		if c == TimestampColumn {
			return "", nil
		}
	}
	return e.alterTimestampColumn(backupTable)
}

func (e *ExternalTableEngine) SetExternalTable(externalTable *exttable.GpfdistExtTable) {
	e.externalTable = externalTable
}
