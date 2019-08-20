package executor

import (
	"database/sql"

	"github.com/pivotal/gp-stream-server/utils/db"
)

type Executor interface {
	Exec() (sql.Result, error)
	Check() error
}

type ExternalTableParameter struct {
	destTable string
	srcTable  string
	conn      db.GPDBConnection
}

func NewExternalTableParameter(destTable, srcTable string,
	conn db.GPDBConnection) *ExternalTableParameter {
	return &ExternalTableParameter{
		destTable: destTable,
		srcTable:  srcTable,
		conn:      conn,
	}
}
