package ext

import (
	"github.com/pivotal/gp-stream-server/server/engine/executor"
	"github.com/pivotal/gp-stream-server/utils/db"
	"github.com/pivotal/gp-stream-server/utils/exttable"
)

var TestTargetTable = "test_table"
var TestFuncInitBackupExecutorForRecovery = (*ExternalTableEngine).initBackupExecutorForRecovery
var TestFuncAddTimeStampColumn = (*ExternalTableEngine).addTimeStampColumn
var TestFuncFindTimeStampColumn = (*ExternalTableEngine).findTimeStampColumn
var TestFuncAlterTimestampColumn = (*ExternalTableEngine).alterTimestampColumn
var TestFuncMappingColumnForBackup = (*ExternalTableEngine).createMappingForBackup
var TestFuncCreateMapping = (*ExternalTableEngine).createMapping

func NewExternalTableEngineForTest(conn db.GPDBConnection,
	config *ExternalTableEngineConfig,
	exec, staging, backup, truncate executor.Executor, re *recoveryExecutor,
) *ExternalTableEngine {
	table := TestTargetTable
	es := &execStatus{
		exec:    exec,
		enabled: false,
	}
	tableExecs := make(map[string]*execStatus)
	tableExecs[table] = es
	backupExecs := make(map[string]executor.Executor)
	backupExecs[table] = backup
	recoveryExecs := make(map[string]recoveryExecutor)
	if re != nil {
		recoveryExecs[table] = *re
	}
	return &ExternalTableEngine{
		conn:          conn,
		config:        config,
		stagingExec:   staging,
		backupExecs:   backupExecs,
		recoveryExecs: recoveryExecs,
		truncateExec:  truncate,
		tableExecs:    tableExecs,
	}
}

func NewRecoveryExecutorForTest(tempStagingExec, recover, tempTruncate executor.Executor) *recoveryExecutor {
	re := &recoveryExecutor{
		tempStagingExec:  tempStagingExec,
		recoveryExec:     recover,
		tempTruncateExec: tempTruncate,
	}
	return re
}

func (e *ExternalTableEngine) SetExternalTableForTest(table *exttable.GpfdistExtTable) {
	e.externalTable = table
}
