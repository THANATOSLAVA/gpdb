package controller

import (
	"database/sql"

	"github.com/greenplum-db/gpss/utils/db"
)

// Session manages a database connection.
type Session struct {
	ID   string
	conn db.GPDBConnection
	task *LoadTask
}

func (s *Session) DB() *sql.DB {
	return s.conn.Connection().ConnPool[0].DB
}
