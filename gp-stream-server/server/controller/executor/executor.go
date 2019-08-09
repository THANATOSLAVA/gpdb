package executor

import "database/sql"

type Executor interface {
	Exec() (sql.Result, error)
	Check() error
}
