package controller

import (
	"github.com/pivotal/gp-stream-server/utils/db"
	"time"
)

// Session manages a database connection.
type Session struct {
	ID               string
	conn             db.GPDBConnection
	task             *LoadTask
	TimeoutInSeconds int32
	CreatedTime      time.Time
	LastActiveTime   time.Time
}
