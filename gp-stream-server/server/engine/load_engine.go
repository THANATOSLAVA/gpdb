package engine

import (
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	"github.com/pivotal/gp-stream-server/server/format"
)

// LoadEngine is a generic interface for data load engine
// The lifecycle of a load engine:
// 		Init()
// 		Check()
// 		for {
//			----batch start-----
// 			ResetExecs()
//			Begin()
//			Execute()
//			Commit() / Rollback()
//			----batch end-----
// 		}
// 		Clean()
// Every iteration of "for loop" is called a batch
type LoadEngine interface {
	GetEngineUniqueID() (string, error)
	Init(container shared.ConfigCommonContainer, format format.Container) (err error)
	Check() error
	ResetExecs([]string) error
	Begin() error
	Execute() (map[string]int64, error)
	Commit() error
	Rollback() error
	Clean() error

	GetRejected(startTime string, endTime string) (int64, error)
	// GetErrorLogSQL returns the sql statement to query the error log for this load engine instance
	GetErrorLogSQL(startTime, endTime string) string
}
