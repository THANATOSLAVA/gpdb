package db

import (
	"fmt"
	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	"strings"
)

var _ SQLQuery = (*CreateTableQuery)(nil)
var _ SQLQuery = (*CreateExternalTableQuery)(nil)

var (
	readable = "READABLE"
	writable = "WRITABLE"
)

// CreateTableQuery represents a CREATE TEMP TABLE query.
type CreateTableQuery struct {
	table *TableExpression
	like  *TableExpression
	as    SQLQuery
	temp  bool
}

// NewCreateTableLikeQuery creates CreateTableQuery using like
func NewCreateTableLikeQuery(table *TableExpression, like *TableExpression, temp bool) *CreateTableQuery {
	return &CreateTableQuery{
		table: table,
		like:  like,
		temp:  temp,
	}
}

// NewCreateTableAsQuery creates CreateTableQuery using as
func NewCreateTableAsQuery(table *TableExpression, as SQLQuery, temp bool) *CreateTableQuery {
	return &CreateTableQuery{
		table: table,
		as:    as,
		temp:  temp,
	}
}

// Construct constructs the query
func (tq *CreateTableQuery) Construct() string {
	var tmp string
	if tq.temp {
		tmp = "TEMP"
	}
	if tq.like != nil {
		return fmt.Sprintf("CREATE %s TABLE %s(LIKE %s)", tmp, tq.table, tq.like)
	}
	if tq.as != nil {
		// refer: https://www.postgresql.org/docs/8.4/sql-createtableas.html
		// we use "limit 0" here because we want to create a table according to the query but without any rows
		// "WITH NO DATA" is not available for greenplum5
		return fmt.Sprintf("CREATE %s TABLE %s as (%s limit 0)", tmp, tq.table, tq.as.Construct())
	}
	return ""
}

// IsDDL returns whether query is DDL, so no EXPLAIN is needed
func (tq *CreateTableQuery) IsDDL() bool {
	return true
}

// CreateExternalTableQuery represents a CREATE EXTERNAL TABLE query.
type CreateExternalTableQuery struct {
	writable      bool
	table         *TableExpression
	like          *TableExpression
	columns       []shared.Column
	location      string
	format        string
	option        string
	encoding      string
	persistentLog bool
	errCount      int64
	errPercent    int
}

func (c *CreateExternalTableQuery) Construct() string {
	readableOrWritable := ""
	if c.writable {
		readableOrWritable = writable
	} else {
		readableOrWritable = readable
	}

	builder := strings.Builder{}
	if c.like != nil {
		builder.WriteString(fmt.Sprintf(`CREATE %s EXTERNAL TABLE %s(LIKE %s) LOCATION('%s') FORMAT '%s'`,
			readableOrWritable, c.table, c.like.String(), c.location, c.format))
	} else {
		builder.WriteString(fmt.Sprintf(`CREATE %s EXTERNAL TABLE %s(%s) LOCATION('%s') FORMAT '%s'`,
			readableOrWritable, c.table, shared.FormatColumnsToString(c.columns), c.location, c.format))
	}
	if c.option != "" {
		builder.WriteString(fmt.Sprintf(`(%s) `, c.option))
	}
	if c.encoding != "" {
		builder.WriteString(fmt.Sprintf(` ENCODING '%s'`, c.encoding))
	}
	if c.errCount != 0 || c.errPercent != 0 {
		if c.persistentLog {
			builder.WriteString(" LOG ERRORS PERSISTENTLY ")
		} else {
			builder.WriteString(" LOG ERRORS ")
		}
	} else {
		gpss.Glogger.Infof("Error log is not enabled for external table %s", c.table)
	}
	if c.errCount != 0 {
		builder.WriteString(fmt.Sprintf("SEGMENT REJECT LIMIT %v ROWS", c.errCount))
	} else if c.errPercent != 0 {
		builder.WriteString(fmt.Sprintf("SEGMENT REJECT LIMIT %v PERCENT", c.errPercent))
	}
	return builder.String()
}

func (c *CreateExternalTableQuery) IsDDL() bool {
	return true
}

func (c *CreateExternalTableQuery) GetWritable() bool {
	return c.writable
}

func (c *CreateExternalTableQuery) SetWritable(writable bool) {
	c.writable = writable
}

func (c *CreateExternalTableQuery) GetTable() *TableExpression {
	return c.table
}

func (c *CreateExternalTableQuery) SetTable(table *TableExpression) {
	c.table = table
}

func (c *CreateExternalTableQuery) GetLike() *TableExpression {
	return c.like
}

func (c *CreateExternalTableQuery) SetLike(like *TableExpression) {
	c.like = like
}

func (c *CreateExternalTableQuery) GetColumns() []shared.Column {
	return c.columns
}

func (c *CreateExternalTableQuery) SetColumns(columns []shared.Column) {
	c.columns = columns
}

func (c *CreateExternalTableQuery) GetLocation() string {
	return c.location
}

func (c *CreateExternalTableQuery) SetLocation(location string) {
	c.location = location
}

func (c *CreateExternalTableQuery) GetFormat() string {
	return c.format
}

func (c *CreateExternalTableQuery) SetFormat(format string) {
	c.format = format
}

func (c *CreateExternalTableQuery) GetOption() string {
	return c.option
}

func (c *CreateExternalTableQuery) SetOption(option string) {
	c.option = option
}

func (c *CreateExternalTableQuery) GetEncoding() string {
	return c.encoding
}

func (c *CreateExternalTableQuery) SetEncoding(encoding string) {
	c.encoding = encoding
}

func (c *CreateExternalTableQuery) GetPersistentLog() bool {
	return c.persistentLog
}

func (c *CreateExternalTableQuery) SetPersistentLog(persistentLog bool) {
	c.persistentLog = persistentLog
}

func (c *CreateExternalTableQuery) GetErrCount() int64 {
	return c.errCount
}

func (c *CreateExternalTableQuery) SetErrCount(errCount int64) {
	c.errCount = errCount
}

func (c *CreateExternalTableQuery) GetErrPercent() int {
	return c.errPercent
}

func (c *CreateExternalTableQuery) SetErrPercent(errPercent int) {
	c.errPercent = errPercent
}

func NewCreateExternalTableQuery() *CreateExternalTableQuery {
	return &CreateExternalTableQuery{}
}
