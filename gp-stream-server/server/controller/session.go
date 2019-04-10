package controller

import (
	"github.com/pivotal/gp-stream-server/utils/db"
)

// Session manages a database connection.
type Session struct {
	ID   string
	conn db.GPDBConnection
	task *LoadTask
}
