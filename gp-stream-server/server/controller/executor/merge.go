package executor

import (
	"database/sql"
	"fmt"
	"strings"

	"github.com/pivotal/gp-stream-server/utils/db"
)

type MergeExecutor interface {
	ExecInsertIntoTemp() (sql.Result, error)
	ExecUpdateDestFromTemp() (sql.Result, error)
	ExecInsertDestFromTemp() (sql.Result, error)
	ExecTruncateTempTable() error
}

func NewMergeExecutor(dstTable, tmpTable, extTable string,
	match []string, update []string, insert []string,
	condition string, conn db.GPDBConnection) MergeExecutor {
	return &MergeExecutorImpl{
		dstTable:  dstTable,
		tmpTable:  tmpTable,
		extTable:  extTable,
		update:    update,
		match:     match,
		insert:    insert,
		condition: condition,
		conn:      conn,
	}
}

type MergeExecutorImpl struct {
	dstTable, tmpTable, extTable string
	match                        []string
	update                       []string
	insert                       []string
	condition                    string
	conn                         db.GPDBConnection
}

func (ex *MergeExecutorImpl) ExecInsertIntoTemp() (sql.Result, error) {
	e := NewInsertExecutor(ex.tmpTable, ex.extTable, ex.insert, ex.conn)
	return e.ExecInsert()
}

func (ex *MergeExecutorImpl) ExecUpdateDestFromTemp() (sql.Result, error) {
	e := NewUpdateExecutor(ex.dstTable, ex.tmpTable, ex.match, ex.update, ex.condition, ex.conn)
	return e.ExecUpdate()
}
func (ex *MergeExecutorImpl) ExecInsertDestFromTemp() (sql.Result, error) {
	q := generateInsertDstFromTmpSQL(ex.dstTable, ex.tmpTable, ex.match, ex.insert)
	return ex.conn.Connection().Exec(q)
}

func (ex *MergeExecutorImpl) ExecTruncateTempTable() error {
	action := fmt.Sprintf("TRUNCATE TABLE %s", ex.tmpTable)
	_, err := ex.conn.Connection().Exec(action)
	return err
}

func generateInsertDstFromTmpSQL(dstTable, tmpTable string, matchColumns []string, insertColumns []string) string {

	insertColumnsQuote := make([]string, len(insertColumns))
	selectColumnsQuote := make([]string, len(insertColumns))
	for idx, columnName := range insertColumns {
		insertColumnsQuote[idx] = db.QuoteIdentifier(columnName)
		selectColumnsQuote[idx] = fmt.Sprintf("from_table.%s", db.QuoteIdentifier(columnName))
	}
	insertColumnsSQL := strings.Join(insertColumnsQuote, ",")
	selectColumnsSQL := strings.Join(selectColumnsQuote, ",")

	matchColumnsQuote := make([]string, len(matchColumns))
	onColumnsQuote := make([]string, len(matchColumns))
	isNullColumnsQuote := make([]string, len(matchColumns))
	for idx, columnName := range matchColumns {
		matchColumnsQuote[idx] = db.QuoteIdentifier(columnName)
		onColumnsQuote[idx] = fmt.Sprintf("into_table.%s = from_table.%s", db.QuoteIdentifier(columnName), db.QuoteIdentifier(columnName))
		isNullColumnsQuote[idx] = fmt.Sprintf("into_table.%s IS NULL", db.QuoteIdentifier(columnName))
	}
	matchColumnsSQL := strings.Join(matchColumnsQuote, ",")
	onColumnsSQL := strings.Join(onColumnsQuote, " AND ")
	isNullColumnsSQL := strings.Join(isNullColumnsQuote, " AND ")

	query := fmt.Sprintf(`INSERT INTO %s (%s) 
	(SELECT %s FROM 
		(SELECT *, row_number() OVER (PARTITION BY %s) AS gpss_row_number FROM %s) 
	AS from_table 
	LEFT OUTER JOIN %s into_table 
	ON %s WHERE %s AND gpss_row_number = 1)`,
		dstTable,
		insertColumnsSQL,
		selectColumnsSQL,
		matchColumnsSQL,
		tmpTable,
		dstTable,
		onColumnsSQL,
		isNullColumnsSQL)
	return query
}
