package db

import (
	"fmt"
	gpss "github.com/pivotal/gp-stream-server"
)

var _ SQLQuery = (*CreateTableQuery)(nil)
var _ SQLQuery = (*CreateExternalTableQuery)(nil)

// CreateTableQuery represents a CREATE TEMP TABLE query.
type CreateTableQuery struct {
	table *TableExpression
	like  *TableExpression
	temp  bool
}

// NewCreateTableQuery creates CreateTableQuery
func NewCreateTableQuery(table *TableExpression, like *TableExpression, temp bool) *CreateTableQuery {
	return &CreateTableQuery{
		table: table,
		like:  like,
		temp:  temp,
	}
}

// Construct constructs the query
func (tq *CreateTableQuery) Construct() string {
	var tmp string
	if tq.temp {
		tmp = "TEMP"
	}
	return fmt.Sprintf("CREATE %s TABLE %s(LIKE %s)", tmp, tq.table, tq.like)
}

// IsDDL returns whether query is DDL, so no EXPLAIN is needed
func (tq *CreateTableQuery) IsDDL() bool {
	return true
}

// CreateExternalTableQuery represents a CREATE EXTERNAL TABLE query.
type CreateExternalTableQuery struct {
	table *TableExpression
	like  *TableExpression
	// e.g. key bytea, value json, meta json
	tableElementList string
	location         string
	format           string
	option           string
	encoding         string
	persistentLog    bool
	errCount         int64
	errPercent       int
}

func (c *CreateExternalTableQuery) Construct() string {
	columns := ""
	if c.like != nil {
		columns = "LIKE " + c.like.String()
	} else {
		columns = c.tableElementList
	}
	extTableQuery := fmt.Sprintf(`CREATE EXTERNAL TABLE %s(%s) LOCATION('%s') FORMAT '%s'`,
		c.table, columns, c.location, c.format)
	if c.option != "" {
		extTableQuery += fmt.Sprintf(`(%s) `, c.option)
	}
	if c.encoding != "" {
		extTableQuery += fmt.Sprintf(` ENCODING '%s'`, c.encoding)
	}

	if c.errCount != 0 || c.errPercent != 0 {
		if c.persistentLog {
			extTableQuery += " LOG ERRORS PERSISTENTLY "
		} else {
			extTableQuery += " LOG ERRORS "
		}
	} else {
		gpss.Glogger.Infof("Error log is not enabled for external table %s", c.table)
	}
	if c.errCount != 0 {
		extTableQuery += fmt.Sprintf("SEGMENT REJECT LIMIT %v ROWS", c.errCount)
	} else if c.errPercent != 0 {
		extTableQuery += fmt.Sprintf("SEGMENT REJECT LIMIT %v PERCENT", c.errPercent)
	}
	return extTableQuery
}

func (c *CreateExternalTableQuery) IsDDL() bool {
	return true
}

func (c *CreateExternalTableQuery) GetLike() *TableExpression {
	return c.like
}

func (c *CreateExternalTableQuery) GetTableElementList() string {
	return c.tableElementList
}

func NewCreateExternalTableQuery(table, like *TableExpression, tableElementList, location, format, option, encoding string,
	persistentLog bool, errCount int64, errPercent int) *CreateExternalTableQuery {
	return &CreateExternalTableQuery{
		table:            table,
		like:             like,
		tableElementList: tableElementList,
		location:         location,
		format:           format,
		option:           option,
		encoding:         encoding,
		persistentLog:    persistentLog,
		errCount:         errCount,
		errPercent:       errPercent,
	}
}
