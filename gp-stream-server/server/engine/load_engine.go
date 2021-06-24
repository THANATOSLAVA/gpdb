package engine

import (
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	"github.com/pivotal/gp-stream-server/server/format"
	"github.com/pivotal/gp-stream-server/utils/db"
)

// LoadEngine is a generic interface for data load engine
type LoadEngine interface {
	InitEngineExecutor(container shared.ConfigCommonContainer, format format.Container) (err error)
	GetRejected(startTime string, endTime string) (int64, error)
	Begin() error
	// Execute returns target table to affected rows map
	Execute() (map[string]int64, error)
	// ResetExecs resets executor status by target table list
	ResetExecs([]string) error
	Check() error
	Commit() error
	Rollback() error
	Clean() error
	GetEngineUniqueID() (string, error)
	GetConnection() db.GPDBConnection
	// GetErrorLogSQL returns the sql statement to query the error log for this load engine instance
	GetErrorLogSQL(startTime, endTime string) string
}
