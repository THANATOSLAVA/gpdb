package ext

import (
	"github.com/pivotal/gp-stream-server/server/engine/executor"
	"github.com/pivotal/gp-stream-server/utils/db"
)

func NewExternalTableEngineForTest(conn db.GPDBConnection,
	config *ExternalTableEngineConfig,
	exec, staging, backup, recovery, truncate executor.Executor,
) *ExternalTableEngine {
	return &ExternalTableEngine{
		conn:         conn,
		config:       config,
		exec:         exec,
		stagingExec:  staging,
		backupExec:   backup,
		recoveryExec: recovery,
		truncateExec: truncate,
	}
}
