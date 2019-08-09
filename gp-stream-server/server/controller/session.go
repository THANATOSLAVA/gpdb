package controller

import (
	"github.com/pivotal/gp-stream-server/utils/db"
	"github.com/pivotal/gp-stream-server/utils/flow"
)

// Session manages a database connection.
type Session struct {
	ID       string
	conn     db.GPDBConnection
	task     *LoadTask
	dataFlow *flow.ChannelFlow
}
