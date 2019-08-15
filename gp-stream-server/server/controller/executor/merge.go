package executor

import (
	"crypto/md5"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"
	"log"
	"strings"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/pivotal/gp-stream-server/utils/db"
	"github.com/pkg/errors"
)

type MergeExecutor interface {
	ExecInsertIntoTemp() (sql.Result, error)
	ExecUpdateDestFromTemp() (sql.Result, error)
	ExecInsertDestFromTemp() (sql.Result, error)
	ExecTruncateTempTable() error
	Executor
}

func NewMergeExecutor(updateMode bool, dstTable, tmpTable, extTable string,
	match []string, update []string, insert []string, ext []string, condition string, conn db.GPDBConnection) MergeExecutor {
	return &MergeExecutorImpl{
		updateMode: updateMode,
		dstTable:   dstTable,
		tmpTable:   tmpTable,
		extTable:   extTable,
		update:     update,
		match:      match,
		insert:     insert,
		ext:        ext,
		condition:  condition,
		conn:       conn,
	}
}

type MergeExecutorImpl struct {
	updateMode                   bool
	dstTable, tmpTable, extTable string
	match                        []string
	update                       []string
	insert                       []string
	ext                          []string
	condition                    string
	conn                         db.GPDBConnection
}

type MergeResult struct {
	updateRows int64
	insertRows int64
}

func (mr *MergeResult) LastInsertId() (int64, error) {
	return 0, nil
}

func (mr *MergeResult) RowsAffected() (int64, error) {
	return mr.updateRows + mr.insertRows, nil
}

func (ex *MergeExecutorImpl) Exec() (sql.Result, error) {
	ex.tmpTable = prepareTempTable(ex.dstTable, true, ex.conn)

	result, err := ex.ExecInsertIntoTemp()
	if err != nil {
		return nil, err
	}
	log.Printf("Insert query result %v\n", result)

	mr := MergeResult{}
	//update
	result, err = ex.ExecUpdateDestFromTemp()
	if err == nil {
		mr.updateRows, _ = result.RowsAffected()
		if !ex.updateMode {
			//insert
			result, err = ex.ExecInsertDestFromTemp()
			if err == nil {
				mr.insertRows, _ = result.RowsAffected()
			} else {
				log.Println("insert dest from temp table err: ", err)
				return nil, err
			}
		}
		err = ex.ExecTruncateTempTable()
		if err == nil {
			return &mr, nil
		} else {
			log.Println("truncate temp table error: ", err)
		}
	} else {
		log.Println("update dest from temp table err: ", err)
	}
	return nil, err
}

func (ex *MergeExecutorImpl) Check() error {
	//Here is out of any transaction, we can't create temp table drop on commit
	ex.tmpTable = prepareTempTable(ex.dstTable, false, ex.conn)
	// Test ExecInsertIntoTemp
	e1 := NewInsertExecutor(ex.tmpTable, ex.extTable, ex.insert, ex.ext, "", ex.conn)
	err := e1.Check()
	if err != nil {
		return err
	}

	// Test UpdateDestFromTemp
	e2 := NewUpdateExecutor(ex.dstTable, ex.tmpTable, ex.match, ex.update, ex.condition, ex.conn)
	err = e2.Check()
	if err != nil {
		return err
	}
	if ex.updateMode {
		empty, err := ex.conn.IsEmptyTable(ex.dstTable)
		if empty {
			return errors.Errorf("Update operation is invalid for empty table: %s", ex.dstTable)
		}
		return err
	}

	sql := "EXPLAIN " + generateInsertDstFromTmpSQL(ex.dstTable, ex.tmpTable, ex.match, ex.insert)
	_, err = ex.conn.Exec(sql)
	return err
}

func (ex *MergeExecutorImpl) ExecInsertIntoTemp() (sql.Result, error) {
	e := NewInsertExecutor(ex.tmpTable, ex.extTable, ex.insert, ex.ext, "", ex.conn)
	return e.ExecInsert()
}

func (ex *MergeExecutorImpl) ExecUpdateDestFromTemp() (sql.Result, error) {
	e := NewUpdateExecutor(ex.dstTable, ex.tmpTable, ex.match, ex.update, ex.condition, ex.conn)
	return e.ExecUpdate()
}
func (ex *MergeExecutorImpl) ExecInsertDestFromTemp() (sql.Result, error) {
	q := generateInsertDstFromTmpSQL(ex.dstTable, ex.tmpTable, ex.match, ex.insert)
	return ex.conn.Exec(q)
}

func (ex *MergeExecutorImpl) ExecTruncateTempTable() error {
	action := fmt.Sprintf("TRUNCATE TABLE %s", ex.tmpTable)
	_, err := ex.conn.Exec(action)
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

func prepareTempTable(targetTable string, drop_on_commit bool, conn db.GPDBConnection) string {
	hasher := md5.New()
	r := make([]byte, 16)
	rand.Read(r)
	hasher.Write(r)
	hash := hex.EncodeToString(hasher.Sum(nil))
	tempTable := "gpsstmp_" + hash
	sql := fmt.Sprintf("CREATE TEMP TABLE %s (LIKE %s)", tempTable, targetTable)
	if drop_on_commit {
		sql += " ON COMMIT DROP"
	}
	_, err := conn.Exec(sql)
	gplog.FatalOnError(err, "Fail to create temp table")
	return tempTable
}
