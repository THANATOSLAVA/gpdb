package engine

import "github.com/pivotal/gp-stream-server/utils/db"

// LoadEngine is a generic interface for data load engine
type LoadEngine interface {
	GetRejected(startTime string, endTime string) (int64, error)
	Begin() error
	Execute() (int64, error)
	Check() error
	Commit() error
	Rollback() error
	Clean() error
	GetTargetTable() string
	GetEngineUniqueID() string
	GetConnection() db.GPDBConnection
}
