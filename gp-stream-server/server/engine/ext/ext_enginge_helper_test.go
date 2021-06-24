package ext

import (
	"github.com/pivotal/gp-stream-server/server/engine/executor"
	"github.com/pivotal/gp-stream-server/utils/db"
)

var target = "test_table"

func NewExternalTableEngineForTest(conn db.GPDBConnection,
	config *ExternalTableEngineConfig,
	exec, staging, backup, truncate executor.Executor, re *recoveryExecutor,
) *ExternalTableEngine {
	table := target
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
