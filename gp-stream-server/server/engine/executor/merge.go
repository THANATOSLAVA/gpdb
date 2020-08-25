package executor

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"

	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/utils/db"
)

// MergeExecutor ingests data in merge(upsert) mode.
// Users choose MATCH_COLUMNS and UPDATE_COLUMNS and ORDER_COLUMNS optionally.
// It's conceptually similar to UPSERT in other db systems:
// if row exists in target table update fields, otherwise insert whole row.
//
// For each batch of data, there can be multiple rows matching the same row in
// target table. If ORDER_COLUMNS is not specified, the result is non-deterministic.
// For serious use cases like CDC, we sort the data using ORDER_COLUMNS and
// choose the row with biggest value.
type MergeExecutor struct {
	conn      db.GPDBConnection
	tempTable *TableExpression

	steps      []SQLQuery
	affected   []int64
	normalMode bool
}

// NewMergeExecutor creates a MergeExecutor instance.
// updateMode: whether do update only or not.
// extparam: external table, target table, db connection.
// match: match column names, usually primary key of target table.
// update: update column names, columns to update if matched.
// order: order column names, used with MATCH_COLUMNS together to decide latest row.
// insert: target column name, usually all columns of target table.
// ext: external table column names, with mapping applied.
// condition: filter rows in update stage.
// filter: filter rows in insert temp stage.
func NewMergeExecutor(conn db.GPDBConnection, destTable, srcTable *TableExpression,
	match []string, update []string, order []string,
	mapping Mapping, updateCondition, deleteCondition, filter string) (*MergeExecutor, error) {

	if len(update) > 0 {
		// Ensure order column also exists in update column
		m := make(Mapping)
		m.Append(update)
		m.Append(order)
		update = m.Names()
	}
	r := make([]byte, 16)
	_, err := rand.Read(r)
	if err != nil {
		return nil, fmt.Errorf("fail to generate random numbers %v", err)
	}
	tempTable := NewTableExpression("", "gpsstmp_"+hex.EncodeToString(r))
	sql := fmt.Sprintf("CREATE TEMP TABLE %s (LIKE %s)", tempTable, destTable)
	_, err = conn.Exec(sql)
	if err != nil {
		return nil, fmt.Errorf("fail to create temp table %v", err)
	}

	insert := mapping.Names()
	if deleteCondition != "" {
		sql = fmt.Sprintf("ALTER TABLE %s ADD COLUMN gpss_delete_condition boolean", tempTable)
		_, err = conn.Exec(sql)
		if err != nil {
			return nil, fmt.Errorf("fail to alter temp table %v", err)
		}

		mapping["gpss_delete_condition"] = deleteCondition
	}
	insertTemp, exprs := mapping.Pairs()

	steps := []SQLQuery{}
	intoTemp := createIntoTempQuery(srcTable, tempTable, insertTemp, exprs, match, order, filter)
	steps = append(steps, intoTemp)

	normalMode := len(update) > 0
	if normalMode {
		normalUpdate := createUpdateQuery(destTable, tempTable, update, match, updateCondition)
		steps = append(steps, normalUpdate)

		normalInsert := createNormalModeInsertQuery(destTable, tempTable, insert, match)
		steps = append(steps, normalInsert)

		if deleteCondition != "" {
			normalDelete := createDeleteTargetQuery(destTable, tempTable, match, false)
			steps = append(steps, normalDelete)
		}
		// Add other steps here also need to modify affected row logic in Exec()
	} else {
		// fast merge mode, all columns will be merged.
		fastDelete := createDeleteTargetQuery(destTable, tempTable, match, true)
		steps = append(steps, fastDelete)

		fastInsert := createFastModeInsertQuery(destTable, tempTable, insert, deleteCondition != "")
		steps = append(steps, fastInsert)

		// Add other steps here also need to modify affected row logic in Exec()
	}

	truncate := NewTruncateQuery(tempTable)
	steps = append(steps, truncate)
	return &MergeExecutor{
		conn:       conn,
		steps:      steps,
		affected:   make([]int64, len(steps)),
		tempTable:  tempTable,
		normalMode: normalMode,
	}, nil
}

// Construct insert into temp table query, apply filter and remove duplicates
// INSERT INTO gpsstmp_xxxx SELECT columns (
// SELECT columns, row_number() OVER (PARTITION BY match ORDER BY order) AS gpss_rank
// FROM (SELECT mapping FROM exttable AS ext WHERE filter) ext
// ) ext WHERE ext.gpss_rank = 1
func createIntoTempQuery(srcTable, tempTable *TableExpression, insert, exprs, match, order []string, filter string) *InsertQuery {
	insertColumns := ToSimpleExprs(insert)
	selectColumns := make([]Expression, len(insert))
	for i := 0; i < len(insert); i++ {
		selectColumns[i] = NewAliasExpression(SimpleExpression(exprs[i]), insert[i])
	}
	var conditions []Expression
	if filter != "" {
		conditions = append(conditions, SimpleExpression(filter))
	}
	selectExt := NewSelectQueryFromTable(selectColumns, srcTable, conditions)
	rankExpr := NewWindowFunctionExpression("row_number", ToNames(match), ToNames(order))
	rankColumn := NewAliasExpression(rankExpr, "gpss_rank")
	alias := "ext"
	columnsWithAlias := AddAlias(insertColumns, alias)
	selectExtWithAlias := selectExt.withAlias(alias)
	selectRank := NewSelectQueryFromSubquery(append(columnsWithAlias, rankColumn), selectExtWithAlias, nil)
	selectRankWithAlias := selectRank.withAlias(alias)
	selectFiltered := NewSelectQueryFromSubquery(columnsWithAlias, selectRankWithAlias, []Expression{SimpleExpression("ext.gpss_rank = 1")})
	intoTemp := NewInsertQuery(tempTable, insertColumns, selectFiltered)
	return intoTemp
}

// Generate SQL for DELETE step of merge mode.
//
// Normal mode:
// DELETE FROM target dest
// USING (SELECT match,gpss_delete_condition FROM temp) tmp
// WHERE dest.col = tmp.col AND tmp.gpss_delete_condition
//
// Fast mode just delete every matching row first.
// gpss_delete_condition is used later in insert.
// Fast mode:
// DELETE FROM target dest
// USING (SELECT match FROM temp) tmp
// WHERE dest.col = tmp.col
func createDeleteTargetQuery(targetTable, tempTable *TableExpression, match []string, fastmode bool) *DeleteQuery {
	conditions := make([]Expression, len(match))
	matchExprs := ToNames(match)
	leftAlias := "dest"
	rightAlias := "tmp"
	for idx, name := range matchExprs {
		left := NewPrefixNameExpression(name, leftAlias)
		right := NewPrefixNameExpression(name, rightAlias)
		conditions[idx] = NewEqualExpression(left, right)
	}
	if !fastmode {
		deleteCondition := SimpleExpression("gpss_delete_condition")
		matchExprs = append(matchExprs, deleteCondition)
		conditions = append(conditions, NewPrefixNameExpression(deleteCondition, rightAlias))
	}

	selectTempTable := NewSelectQueryFromTable(matchExprs, tempTable, nil)
	target := NewAliasExpression(targetTable, leftAlias)
	using := selectTempTable.withAlias(rightAlias)
	return NewDeleteQuery(target, using, conditions)
}

func createUpdateQuery(targetTable, tempTable *TableExpression, update, match []string, condition string) *UpdateQuery {
	return NewUpdateQuery(targetTable, tempTable, update, match, condition)
}

// Generate SQL for insert stage of normal mode.
// Insert non-matching rows into target table.
//
// INSERT INTO target (columns)
// SELECT columns FROM tmp from_table
// LEFT OUTER JOIN target into_table
// ON into_table.col = from_table.col
// WHERE into_table.col is NULL
func createNormalModeInsertQuery(targetTable, tempTable *TableExpression, insert, match []string) *InsertQuery {
	leftAlias := "into_table"
	rightAlias := "from_table"
	on := make([]Expression, len(match))
	isnull := make([]Expression, len(match))

	matchExprs := ToNames(match)
	for i, c := range matchExprs {
		left := NewPrefixNameExpression(c, leftAlias)
		right := NewPrefixNameExpression(c, rightAlias)
		on[i] = NewEqualExpression(left, right)

		isnull[i] = SimpleExpression(left.String() + " IS NULL")
	}
	insertColumns := ToNames(insert)
	selectColumns := make([]Expression, len(insert))
	for i, c := range insertColumns {
		selectColumns[i] = NewPrefixNameExpression(c, rightAlias)
	}
	join := newJoinSubExpression("LEFT OUTER", targetTable.withAlias(leftAlias), on)
	from := NewSelectJoinQueryFromTable(selectColumns, tempTable.withAlias(rightAlias), join, isnull)
	return NewInsertQuery(targetTable, insertColumns, from)
}

func createFastModeInsertQuery(targetTable, tempTable *TableExpression, insert []string, hasDeleteCondition bool) SQLQuery {
	var conditions []Expression
	if hasDeleteCondition {
		conditions = append(conditions, SimpleExpression("NOT gpss_delete_condition"))
	}
	columns := ToNames(insert)
	from := NewSelectQueryFromTable(columns, tempTable, conditions)
	return NewInsertQuery(targetTable, columns, from)
}

// Exec starts merge execution.
// 1. Create temp table like target table
// 2. Insert into temp table. Mapping, filter, match&order are done here.
// 3. Update target table with matching columns.
// 4. Insert into target table with non-matching columns.
func (ex *MergeExecutor) Exec() (sql.Result, error) {
	for i, step := range ex.steps {
		sql := step.Construct()
		result, err := ex.conn.Exec(sql)
		if err != nil {
			return nil, err
		}
		ex.affected[i], _ = result.RowsAffected()
	}

	if ex.normalMode {
		// 0 INTO TEMP
		// 1 UPDATE
		// 2 INSERT
		// 3 DELETE
		// 4 TRUNCATE
		inserted := ex.affected[2]
		updated := ex.affected[1]
		return execResult(inserted + updated), nil
	}

	// fast mode
	// 0 INTO TEMP
	// 1 DELETE
	// 2 INSERT
	// 3 TRUNCATE
	return execResult(ex.affected[2]), nil
}

// Check simulates execution SQL and check for syntax error.
func (ex *MergeExecutor) Check() (err error) {
	for _, step := range ex.steps {
		if step.IsDDL() {
			continue
		}
		q := "EXPLAIN " + step.Construct()
		gpss.Glogger.Debugln("SQL syntax check:", q)
		_, err := ex.conn.Exec(q)

		if err != nil {
			return err
		}
	}

	return nil
}

type execResult int64

// LastInsertId returns 0 always.
func (mr execResult) LastInsertId() (int64, error) {
	return 0, nil
}

// RowsAffected combines updated and inserted rows.
func (mr execResult) RowsAffected() (int64, error) {
	return int64(mr), nil
}
