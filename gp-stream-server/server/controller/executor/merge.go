package executor

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"
	"strings"

	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/utils/db"
	"github.com/pivotal/gp-stream-server/utils/util"
	"github.com/pkg/errors"
)

func quoteColumns(in []string) []string {
	if in == nil {
		return nil
	}
	out := make([]string, len(in))
	for i, p := range in {
		out[i] = db.QuoteIdentifier(p)
	}
	return out
}

func columnExist(columns []string, col string) bool {
	for _, c := range columns {
		if col == c {
			return true
		}
	}
	return false
}

// NewMergeExecutor creates a MergeExecutor instance.
// updateMode: whether do update only or not.
// extparam: external table, target table, db conneciton.
// match: match column names, usually primary key of target table.
// update: update column names, columns to update if matched.
// order: order column names, used with MATCH_COLUMNS together to decide latest row.
// insert: target column name, usually all columns of target table.
// ext: external table column names, with mapping applied.
// condition: filter rows in update stage.
// filter: filter rows in insert temp stage.
func NewMergeExecutor(updateMode bool, extparam *ExternalTableParameter,
	match []string, update []string, order []string, insert []string,
	ext []string, updateCondition, deleteCondition, filter string) *MergeExecutor {
	if len(update) > 0 {
		// Ensure order column also exists in update column
		for _, o := range order {
			if !columnExist(update, o) {
				update = append(update, o)
			}
		}
	}

	return &MergeExecutor{
		updateMode:      updateMode,
		srcTable:        extparam.srcTable,
		destTable:       extparam.destTable,
		conn:            extparam.conn,
		update:          quoteColumns(update),
		match:           quoteColumns(match),
		order:           quoteColumns(order),
		insert:          quoteColumns(insert),
		ext:             ext,
		updateCondition: updateCondition,
		deleteCondition: deleteCondition,
		filter:          filter,
	}
}

// MergeExecutor ingests data in merge mode.
// Users choose MATCH_COLUMNS and UPDATE_COLUMNS and ORDER_COLUMNS optionally.
// It's conceptually similar to UPSERT in other db systems:
// if row exists in target table update fields, otherwise insert whole row.
//
// For each batch of data, there can be multiple rows matching the same row in
// target table. If ORDER_COLUMNS is not specified, the result is non-deterministic.
// For serious use cases like CDC, we sort the data using ORDER_COLUMNS and
// choose the row with biggest value.
type MergeExecutor struct {
	updateMode bool

	srcTable  string
	destTable string
	conn      db.GPDBConnection

	match           []string
	update          []string
	order           []string
	insert          []string
	ext             []string
	updateCondition string
	deleteCondition string
	filter          string
}

// Exec starts merge execution.
// 1. Create temp table like target table
// 2. Insert into temp table. Mapping, filter, match&order are done here.
// 3. Update target table with matching columns.
// 4. Insert into target table with non-matching columns.
func (ex *MergeExecutor) Exec() (sql.Result, error) {
	var err error
	tmpTable, err := ex.prepareTempTable(ex.destTable, true, ex.conn)
	if nil != err {
		return nil, err
	}
	result, err := ex.ExecInsertIntoTemp(tmpTable)
	if err != nil {
		return nil, err
	}
	gpss.Glogger.Debugf("Insert query result %v", result)

	mr := MergeResult{}

	if len(ex.update) == 0 {
		// Fast merge mode.
		// First delete matching rows from dest table and insert whole temp table.
		// This is significantly faster than partial mode below because it only
		// needs one JOIN between temp table and dest table for DELETE, whereas
		// partial mode needs at least two for UPDATE and INSERT.
		_, err = ex.ExecDeleteDest(tmpTable)
		if err != nil {
			gpss.Glogger.Debugf("delete dest using temp table err: %v", err)
			return nil, err
		}

		// Affected rows of INSERT query should cover delete query.
		result, err = ex.ExecFullInsertDestFromTemp(tmpTable)
		if err != nil {
			gpss.Glogger.Debugf("insert dest from temp table err: %v", err)
			return nil, err
		}
		mr.insertRows, _ = result.RowsAffected()
	} else {
		//update
		result, err = ex.ExecUpdateDestFromTemp(tmpTable)
		if err != nil {
			gpss.Glogger.Debugf("update dest from temp table err: %v", err)
			return nil, err
		}

		mr.updateRows, _ = result.RowsAffected()
		if !ex.updateMode {
			// Partial merge mode.
			result, err = ex.ExecInsertDestFromTemp(tmpTable)
			if err != nil {
				gpss.Glogger.Debugf("insert dest from temp table err: %v", err)
				return nil, err
			}
			mr.insertRows, _ = result.RowsAffected()
			if ex.deleteCondition != "" {
				result, err = ex.ExecDeleteDest(tmpTable)
				if err != nil {
					gpss.Glogger.Debugf("delete dest using temp table err: %v", err)
					return nil, err
				}
				// TODO: we treat RowsAffected as INSERT number in KafkaProgress
				// how to reflect delete?
				deletedRows, _ := result.RowsAffected()
				gpss.Glogger.Debugf("DELETE %v", deletedRows)
			}
		}
	}

	err = ex.ExecTruncateTempTable(tmpTable)
	if err != nil {
		gpss.Glogger.Debugf("truncate temp table error: %v", err)
		return nil, err
	}
	return &mr, nil
}

// Check simulates execution SQL and check for syntax error.
func (ex *MergeExecutor) Check() (err error) {
	//Here is out of any transaction, we can't create temp table drop on commit
	tmpTable, err := ex.prepareTempTable(ex.destTable, false, ex.conn)
	if nil != err {
		return err
	}
	// Test ExecInsertIntoTemp
	e1 := ex.generateInsertExecutor(tmpTable)
	err = e1.Check()
	if err != nil {
		return err
	}

	var sql string
	if len(ex.update) == 0 {
		// Fast merge mode.
		// First delete matching rows from dest table and insert whole temp table.
		// This is significantly faster than partial mode below because it only
		// needs one JOIN between temp table and dest table for DELETE, whereas
		// partial mode needs at least two for UPDATE and INSERT.
		sql = "EXPLAIN " + ex.generateDeleteDestSQL(tmpTable)
		gpss.Glogger.Debugf("Test DELETE query: %v", sql)
		_, err = ex.conn.Exec(sql)
		if err != nil {
			return err
		}
		sql = "EXPLAIN " + ex.generateFullInsertDstFromTmpSQL(ex.destTable, tmpTable, ex.match, ex.insert)
		gpss.Glogger.Debugf("Test INSERT query: %v", sql)
		_, err = ex.conn.Exec(sql)
		return err
	}

	// Test UpdateDestFromTemp
	updateParams := NewExternalTableParameter(ex.destTable, tmpTable, ex.conn)
	e2 := NewUpdateExecutor(updateParams, ex.match, ex.update, ex.updateCondition)
	err = e2.Check()
	if err != nil {
		return err
	}
	if ex.updateMode {
		empty, err := ex.conn.IsEmptyTable(ex.destTable)
		if empty {
			return errors.Errorf("Update operation is invalid for empty table: %s", ex.destTable)
		}
		return err
	}

	query := ex.generateInsertDstFromTmpSQL(ex.destTable, tmpTable, ex.match, ex.insert)
	gpss.Glogger.Debugf("Test MERGE query: %v", query)
	sql = "EXPLAIN " + query
	_, err = ex.conn.Exec(sql)
	return err
}

// ExecInsertIntoTemp does insert into temp step.
func (ex *MergeExecutor) ExecInsertIntoTemp(tmpTable string) (sql.Result, error) {
	e := ex.generateInsertExecutor(tmpTable)
	return e.Exec()
}

// ExecUpdateDestFromTemp does update matching row step.
func (ex *MergeExecutor) ExecUpdateDestFromTemp(tmpTable string) (sql.Result, error) {
	p := NewExternalTableParameter(ex.destTable, tmpTable, ex.conn)
	e := NewUpdateExecutor(p, ex.match, ex.update, ex.updateCondition)
	return e.Exec()
}

// ExecInsertDestFromTemp does insert non-matching row step.
func (ex *MergeExecutor) ExecInsertDestFromTemp(tmpTable string) (sql.Result, error) {
	q := ex.generateInsertDstFromTmpSQL(ex.destTable, tmpTable, ex.match, ex.insert)
	gpss.Glogger.Debugf("MERGE query: %v", q)
	return ex.conn.Exec(q)
}

// ExecFullInsertDestFromTemp insert whole temp table into dest table.
func (ex *MergeExecutor) ExecFullInsertDestFromTemp(tmpTable string) (sql.Result, error) {
	q := ex.generateFullInsertDstFromTmpSQL(ex.destTable, tmpTable, ex.match, ex.insert)
	gpss.Glogger.Debugf("INSERT query: %v", q)
	return ex.conn.Exec(q)
}

// ExecDeleteDest does delete matching row step
func (ex *MergeExecutor) ExecDeleteDest(tmpTable string) (sql.Result, error) {
	q := ex.generateDeleteDestSQL(tmpTable)
	gpss.Glogger.Debugf("DELETE query: %v", q)
	return ex.conn.Exec(q)
}

// ExecTruncateTempTable cleans temp table.
func (ex *MergeExecutor) ExecTruncateTempTable(tmpTable string) error {
	action := fmt.Sprintf("TRUNCATE TABLE %s", tmpTable)
	_, err := ex.conn.Exec(action)
	return err
}

// Used in fast merge mode.
// Just insert the whole temp table into dest table.
// We still need to specify column names here because temp table can have gpss_delete_condition.
func (ex *MergeExecutor) generateFullInsertDstFromTmpSQL(dstTable, tmpTable string, matchColumns []string, insertColumns []string) string {
	columnsSQL := strings.Join(ex.insert, ",")
	q := fmt.Sprintf(`INSERT INTO %s(%s) SELECT %s FROM %s`,
		ex.destTable, columnsSQL, columnsSQL, tmpTable)
	if ex.deleteCondition != "" {
		// Matching rows are already deleted in the previous step.
		// Avoid insert them back if marked to be deleted.
		q += " WHERE NOT gpss_delete_condition"
	}
	return q
}

// Generates SQL for insert non-matching step.
// Do left outer join between target and temp table.
// For non-matching rows, MATCH_COLUMN is NULL in the join result.
// Insert those rows into target table.
func (ex *MergeExecutor) generateInsertDstFromTmpSQL(dstTable, tmpTable string, matchColumns []string, insertColumns []string) string {
	selectColumns := make([]string, len(insertColumns))
	for idx, columnName := range insertColumns {
		selectColumns[idx] = fmt.Sprintf("from_table.%s", columnName)
	}
	insertColumnsSQL := strings.Join(insertColumns, ",")
	selectColumnsSQL := strings.Join(selectColumns, ",")

	onColumns := make([]string, len(matchColumns))
	isNullColumns := make([]string, len(matchColumns))
	for idx, columnName := range matchColumns {
		onColumns[idx] = fmt.Sprintf("into_table.%s = from_table.%s", columnName, columnName)
		isNullColumns[idx] = fmt.Sprintf("into_table.%s IS NULL", columnName)
	}
	onColumnsSQL := strings.Join(onColumns, " AND ")
	isNullColumnsSQL := strings.Join(isNullColumns, " AND ")

	return fmt.Sprintf(`INSERT INTO %s (%s) 
		(SELECT %s FROM %s from_table
		LEFT OUTER JOIN %s into_table 
		ON %s WHERE %s)`,
		dstTable,
		insertColumnsSQL,
		selectColumnsSQL,
		tmpTable,
		dstTable,
		onColumnsSQL,
		isNullColumnsSQL)
}

// Create a temp table to load data from external table.
func (ex *MergeExecutor) prepareTempTable(targetTable string, dropOnCommit bool, conn db.GPDBConnection) (string, error) {
	r := make([]byte, 16)
	_, err := rand.Read(r)
	if err != nil {
		return "", util.ErrWrap(err, "fail to generate random numbers")
	}
	hash := hex.EncodeToString(r)
	tempTable := "gpsstmp_" + hash
	sql := fmt.Sprintf("CREATE TEMP TABLE %s (LIKE %s)", tempTable, targetTable)
	if dropOnCommit {
		sql += " ON COMMIT DROP"
	}
	_, err = conn.Exec(sql)
	if err != nil {
		return "", util.ErrWrap(err, "fail to create temp table")
	}

	if ex.deleteCondition != "" {
		sql = fmt.Sprintf("ALTER TABLE %s ADD COLUMN gpss_delete_condition boolean", tempTable)
		_, err = conn.Exec(sql)
		if err != nil {
			return "", util.ErrWrap(err, "fail to alter temp table")
		}
	}

	return tempTable, nil
}

// Create the InsertExecutor for temp table step.
// Instead of using external table directly, we do matching and ordering here
// with a subquery. This will remove duplicated rows with smaller values.
// Because we add rank() or row_number() column, "SELECT *" no longer works in
// outer queries. So we must explicitly specify all column names.
func (ex *MergeExecutor) generateInsertExecutor(tmpTable string) InsertExecutor {
	matchColumnSQL := strings.Join(ex.match, ",")
	insert := ex.insert
	ext := ex.ext

	// Add DELETE_CONDTION to insert column and ext mapping.
	// gpss_delete_condition column is added when temp table is created.
	if ex.deleteCondition != "" {
		insert = append(insert, "gpss_delete_condition")
		ext = append(ext, ex.deleteCondition)
	}

	filter := ""
	if ex.filter != "" {
		filter = " WHERE " + ex.filter
	}
	selectColumnsWithMappingParts := make([]string, len(insert))
	for i := 0; i < len(insert); i++ {
		selectColumnsWithMappingParts[i] = fmt.Sprintf("%s AS %s", ext[i], insert[i])
	}

	selectColumnsWithMapping := strings.Join(selectColumnsWithMappingParts, ",")
	selectColumns := strings.Join(insert, ",")
	var srcTable string
	// Filter out duplicates using MATCH_COLUMNS
	if len(ex.order) == 0 {
		// No ORDER_COLUMNS, use row_number() to select randomly
		srcTable = fmt.Sprintf(`(SELECT %s,
			row_number() OVER (PARTITION BY %s) AS gpss_rank
			FROM (SELECT %s FROM %s AS ext %s) ext) ext`,
			selectColumns, matchColumnSQL,
			selectColumnsWithMapping, ex.srcTable, filter)
	} else {
		// ORDER_COLUMNS presents, sort rows and use rank() to select top value.
		orderColumnsPart := make([]string, len(ex.order))
		for i, o := range ex.order {
			orderColumnsPart[i] = o + " DESC"
		}
		orderColumnSQL := strings.Join(orderColumnsPart, ",")
		srcTable = fmt.Sprintf(`(SELECT %s,
			row_number() OVER (PARTITION BY %s ORDER BY %s) AS gpss_rank
			FROM (SELECT %s FROM %s AS ext %s) ext) ext`,
			selectColumns, matchColumnSQL, orderColumnSQL,
			selectColumnsWithMapping, ex.srcTable, filter)
	}

	p := NewExternalTableParameter(tmpTable, srcTable, ex.conn)
	return NewInsertExecutor(p, insert, insert, "ext.gpss_rank = 1")
}

// Generate SQL for DELETE step.
// For normal merge mode delete rows that match columns and gpss_delete_condition is true.
// For fast merge mode, delete all matching rows.
func (ex *MergeExecutor) generateDeleteDestSQL(tmpTable string) string {
	match := ex.match
	matchColumnSQL := strings.Join(match, ",")
	onColumns := make([]string, len(match))
	for idx, columnName := range match {
		onColumns[idx] = fmt.Sprintf("dest.%s = tmp.%s", columnName, columnName)
	}
	onColumnsSQL := strings.Join(onColumns, " AND ")
	if len(ex.update) > 0 {
		return fmt.Sprintf(`DELETE FROM %s dest
		USING (SELECT %s,gpss_delete_condition FROM %s) tmp
		WHERE %s AND tmp.gpss_delete_condition`,
			ex.destTable, matchColumnSQL, tmpTable, onColumnsSQL)
	}

	return fmt.Sprintf(`DELETE FROM %s dest USING (SELECT %s FROM %s) tmp WHERE %s`,
		ex.destTable, matchColumnSQL, tmpTable, onColumnsSQL)
}

// MergeResult implments sql.Result for merge operation.
type MergeResult struct {
	updateRows int64
	insertRows int64
}

// LastInsertId returns 0 always.
func (mr *MergeResult) LastInsertId() (int64, error) {
	return 0, nil
}

// RowsAffected combines updated and inserted rows.
func (mr *MergeResult) RowsAffected() (int64, error) {
	return mr.updateRows + mr.insertRows, nil
}
