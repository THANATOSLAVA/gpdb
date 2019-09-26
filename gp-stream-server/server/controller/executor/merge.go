package executor

import (
	"crypto/md5"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"
	"log"
	"strings"

	"github.com/pivotal/gp-stream-server/utils/db"
	"github.com/pivotal/gp-stream-server/utils/util"
	"github.com/pkg/errors"
)

type MergeExecutor interface {
	ExecInsertIntoTemp() (sql.Result, error)
	ExecUpdateDestFromTemp() (sql.Result, error)
	ExecInsertDestFromTemp() (sql.Result, error)
	ExecTruncateTempTable() error
	Executor
}

func NewMergeExecutor(updateMode bool, extparam *ExternalTableParameter, tmpTable string,
	match []string, update []string, insert []string, ext []string, condition, filter string) MergeExecutor {
	return &MergeExecutorImpl{
		updateMode:   updateMode,
		insertParams: NewExternalTableParameter(tmpTable, extparam.srcTable, extparam.conn),
		updateParams: NewExternalTableParameter(extparam.destTable, tmpTable, extparam.conn),
		tmpTable:     tmpTable,
		update:       update,
		match:        match,
		insert:       insert,
		ext:          ext,
		condition:    condition,
		filter:       filter,
	}
}

type MergeExecutorImpl struct {
	updateMode   bool
	insertParams *ExternalTableParameter
	updateParams *ExternalTableParameter
	tmpTable     string
	match        []string
	update       []string
	insert       []string
	ext          []string
	condition    string
	filter       string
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
	var err error
	ex.tmpTable, err = prepareTempTable(ex.updateParams.destTable, true, ex.updateParams.conn)
	if nil != err {
		return nil, err
	}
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

func (ex *MergeExecutorImpl) Check() (err error) {
	//Here is out of any transaction, we can't create temp table drop on commit
	ex.tmpTable, err = prepareTempTable(ex.updateParams.destTable, false, ex.updateParams.conn)
	if nil != err {
		return err
	}
	// Test ExecInsertIntoTemp
	ex.insertParams.destTable = ex.tmpTable
	e1 := NewInsertExecutor(ex.insertParams, ex.insert, ex.ext, ex.filter)
	err = e1.Check()
	if err != nil {
		return err
	}

	// Test UpdateDestFromTemp
	ex.updateParams.srcTable = ex.tmpTable
	e2 := NewUpdateExecutor(ex.updateParams, ex.match, ex.update, ex.condition)
	err = e2.Check()
	if err != nil {
		return err
	}
	if ex.updateMode {
		empty, err := ex.updateParams.conn.IsEmptyTable(ex.updateParams.destTable)
		if empty {
			return errors.Errorf("Update operation is invalid for empty table: %s", ex.updateParams.destTable)
		}
		return err
	}

	sql := "EXPLAIN " + generateInsertDstFromTmpSQL(ex.insertParams.destTable, ex.tmpTable, ex.match, ex.insert)
	_, err = ex.insertParams.conn.Exec(sql)
	return err
}

func (ex *MergeExecutorImpl) ExecInsertIntoTemp() (sql.Result, error) {
	ex.insertParams.destTable = ex.tmpTable
	e := NewInsertExecutor(ex.insertParams, ex.insert, ex.ext, ex.filter)
	return e.Exec()
}

func (ex *MergeExecutorImpl) ExecUpdateDestFromTemp() (sql.Result, error) {
	ex.updateParams.srcTable = ex.tmpTable
	e := NewUpdateExecutor(ex.updateParams, ex.match, ex.update, ex.condition)
	return e.Exec()
}
func (ex *MergeExecutorImpl) ExecInsertDestFromTemp() (sql.Result, error) {
	q := generateInsertDstFromTmpSQL(ex.updateParams.destTable, ex.tmpTable, ex.match, ex.insert)
	return ex.insertParams.conn.Exec(q)
}

func (ex *MergeExecutorImpl) ExecTruncateTempTable() error {
	action := fmt.Sprintf("TRUNCATE TABLE %s", ex.tmpTable)
	_, err := ex.updateParams.conn.Exec(action)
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

func prepareTempTable(targetTable string, drop_on_commit bool, conn db.GPDBConnection) (string, error) {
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
	return tempTable, util.ErrWrap(err, "fail to create temp table")
}
