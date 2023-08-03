package executor

import (
	"database/sql"
	"fmt"

	"github.com/pivotal/gp-stream-server/utils/db"
	"github.com/pivotal/gp-stream-server/utils/util"
)

/*
 * MergeExecutor.normalMode
 * = 0 means normal mode = non fast mode
 * = 1 means fast mode
 * = 2 means fast mode with upsert
 */
const (
	NonFastMode int = iota
	FastMode
	FastModeUpsert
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
	tempTable *db.TableExpression

	steps      []db.SQLQuery
	affected   []int64
	normalMode int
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
// filter: filter rows of input in insert temp stage.
// outputFilter: filter rows of output in insert temp stage.
func NewMergeExecutor(conn db.GPDBConnection, destTable, sourceTable *db.TableExpression, mapping Mapping, filter string, outputFilter string,
	match []string, update []string, order []string, updateCondition, deleteCondition string) (*MergeExecutor, error) {
	tempTable := db.NewTempTableExpression()
	if _, err := conn.ExecSQLQuery(db.NewCreateTableLikeQuery(tempTable, destTable, true)); err != nil {
		return nil, fmt.Errorf("fail to create temp table %v", err)
	}

	// note: targetColumns doesn't contain column gpss_delete_condition
	targetColumns := mapping.ToTargetColumnExpressions("")
	if deleteCondition != "" {
		const deleteConditionColumn = "gpss_delete_condition"
		condition := db.NewColumnExpression(deleteConditionColumn, "boolean")
		if _, err := conn.ExecSQLQuery(db.NewAddColumnQuery(tempTable, condition)); err != nil {
			return nil, fmt.Errorf("fail to alter temp table %v", err)
		}
		mapping.AddMapping(deleteConditionColumn, deleteCondition)
	}

	normalMode := FastMode
	if len(update) > 0 {
		normalMode = NonFastMode
		// Ensure order column also exists in update column
		set := make(map[string]struct{})
		for _, c := range update {
			set[c] = struct{}{}
		}
		for _, c := range order {
			if _, ok := set[c]; !ok {
				set[c] = struct{}{}
				update = append(update, c)
			}
		}
	}

	var steps []db.SQLQuery
	// note: this mapping may already contain column gpss_delete_condition
	steps = append(steps, createIntoTempQuery(sourceTable, tempTable, mapping, match, order, filter, outputFilter))

	if normalMode == NonFastMode {
		normalUpdate := db.NewUpdateQuery(destTable, tempTable, update, match, updateCondition)
		steps = append(steps, normalUpdate)

		normalInsert := createNormalModeInsertQuery(destTable, tempTable, targetColumns, match)
		steps = append(steps, normalInsert)

		if deleteCondition != "" {
			normalDelete := createDeleteTargetQuery(destTable, tempTable, match, false)
			steps = append(steps, normalDelete)
		}
		// Add other steps here also need to modify affected row logic in Exec()
	} else {
		if supportUpsert(conn, destTable, match) {
			normalMode = FastModeUpsert
			allcols := mapping.ToTargetStrings()
			/*
			 * diff matches from all cols
			 *
			 * (1) INSERT INTO tbl (a, b) SELECT * FROM tbl_tmp ON CONFLICT (a) DO UPDATE SET b = EXCLUDED.b;
			 * (2) INSERT INTO tbl (a, b) SELECT * FROM tbl_tmp ON CONFLICT (a) DO UPDATE SET a = EXCLUDED.a, b = EXCLUDED.b;
			 * SQL-(1) is correct, SQL-(2) will error out because CONFLICT and UPDATE SET operate the same column,
			 * so we need to diff matches out from all cols
			 */
			set := util.DiffStrings(allcols, match)

			fastUpesert := createUpsertTargetQuery(destTable, tempTable, targetColumns, set, match, deleteCondition != "")
			steps = append(steps, fastUpesert)

			// Add other steps here also need to modify affected row logic in Exec()
		} else {
			// fast merge mode, all columns will be merged.

			fastDelete := createDeleteTargetQuery(destTable, tempTable, match, true)
			steps = append(steps, fastDelete)

			fastInsert := createFastModeInsertQuery(destTable, tempTable, targetColumns, deleteCondition != "")
			steps = append(steps, fastInsert)

			// Add other steps here also need to modify affected row logic in Exec()
		}
	}

	truncate := db.NewTruncateQuery(tempTable)
	steps = append(steps, truncate)
	return &MergeExecutor{
		steps:      steps,
		affected:   make([]int64, len(steps)),
		tempTable:  tempTable,
		normalMode: normalMode,
	}, nil
}

// Construct insert into temp table query, apply filter and remove duplicates
// INSERT INTO gpsstmp_xxxx SELECT columns (
// SELECT columns, row_number() OVER (PARTITION BY match ORDER BY order) AS gpss_rank
// FROM (SELECT mapping FROM source AS ext WHERE filter) ext
// ) ext WHERE ext.gpss_rank = 1
func createIntoTempQuery(sourceTable, tempTable *db.TableExpression, mapping Mapping, match, order []string, filter string, outputFilter string) *db.InsertQuery {
	const sourceAlias, rankAlias, rowNumberFunc = "ext", "gpss_rank", "row_number"
	// ext.gpss_rank = 1
	rankFilterExpression := db.SimpleExpression(fmt.Sprintf("%s.%s = 1", sourceAlias, rankAlias))
	columnsWithAlias := mapping.ToTargetColumnExpressions(sourceAlias)
	columnsWithoutAlias := mapping.ToTargetColumnExpressions("")

	selectSource := mapping.ToSelectQuery(sourceTable, true, filter, outputFilter).WithAlias(sourceAlias)
	rankColumn := db.NewAliasExpression(NewWindowFunctionExpression(rowNumberFunc, db.ToNames(match), db.ToNames(order)), rankAlias)
	selectRank := db.NewSelectQueryFromSubQuery(append(columnsWithAlias, rankColumn), selectSource).WithAlias(sourceAlias)
	selectFiltered := db.NewSelectQueryFromSubQuery(columnsWithAlias, selectRank, rankFilterExpression)
	return db.NewInsertQuery(tempTable, columnsWithoutAlias, selectFiltered)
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
func createDeleteTargetQuery(targetTable, tempTable *db.TableExpression, match []string, fastmode bool) *db.DeleteQuery {
	conditions := make([]db.Expression, len(match))
	matchExprs := db.ToNames(match)
	leftAlias := "dest"
	rightAlias := "tmp"
	for idx, name := range matchExprs {
		left := db.NewPrefixNameExpression(name, leftAlias)
		right := db.NewPrefixNameExpression(name, rightAlias)
		conditions[idx] = db.NewEqualExpression(left, right)
	}
	if !fastmode {
		deleteCondition := db.SimpleExpression("gpss_delete_condition")
		matchExprs = append(matchExprs, deleteCondition)
		conditions = append(conditions, db.NewPrefixNameExpression(deleteCondition, rightAlias))
	}

	selectTempTable := db.NewSelectQueryFromTable(matchExprs, tempTable, nil)
	target := db.NewAliasExpression(targetTable, leftAlias)
	using := selectTempTable.WithAlias(rightAlias)
	return db.NewDeleteUsingQuery(target, using, conditions)
}

// Generate SQL for insert stage of normal mode.
// Insert non-matching rows into target table.
//
// INSERT INTO target (columns)
// SELECT columns FROM tmp from_table
// LEFT OUTER JOIN target into_table
// ON into_table.col = from_table.col
// WHERE into_table.col is NULL
func createNormalModeInsertQuery(targetTable, tempTable *db.TableExpression, targetColumns []db.Expression, match []string) *db.InsertQuery {
	leftAlias := "into_table"
	rightAlias := "from_table"
	on := make([]db.Expression, len(match))
	isnull := make([]db.Expression, len(match))

	matchExprs := db.ToNames(match)
	for i, c := range matchExprs {
		left := db.NewPrefixNameExpression(c, leftAlias)
		right := db.NewPrefixNameExpression(c, rightAlias)
		on[i] = db.NewEqualExpression(left, right)

		isnull[i] = db.SimpleExpression(left.String() + " IS NULL")
	}
	selectColumns := make([]db.Expression, len(targetColumns))
	for i, c := range targetColumns {
		selectColumns[i] = db.NewPrefixNameExpression(c, rightAlias)
	}
	join := db.NewJoinSubExpression("LEFT OUTER", targetTable.WithAlias(leftAlias), on)
	from := db.NewSelectJoinQueryFromTable(selectColumns, tempTable.WithAlias(rightAlias), join, isnull)
	return db.NewInsertQuery(targetTable, targetColumns, from)
}

func createFastModeInsertQuery(targetTable, tempTable *db.TableExpression, targetColumns []db.Expression, hasDeleteCondition bool) db.SQLQuery {
	var conditions []db.Expression
	if hasDeleteCondition {
		conditions = append(conditions, db.SimpleExpression("NOT gpss_delete_condition"))
	}
	from := db.NewSelectQueryFromTable(targetColumns, tempTable, conditions)
	return db.NewInsertQuery(targetTable, targetColumns, from)
}

func createUpsertTargetQuery(targetTable, tempTable *db.TableExpression, targetColumns []db.Expression, set []string, constraint []string, hasDeleteCondition bool) db.SQLQuery {
	var conditions []db.Expression
	if hasDeleteCondition {
		conditions = append(conditions, db.SimpleExpression("NOT gpss_delete_condition"))
	}
	from := db.NewSelectQueryFromTable(targetColumns, tempTable, conditions)
	return db.NewUpsertQuery(targetTable, targetColumns, from, set, constraint)
}

// Exec starts merge execution.
// 1. Create temp table like target table
// 2. Insert into temp table. Mapping, filter, match&order are done here.
// 3. Update target table with matching columns.
// 4. Insert into target table with non-matching columns.
func (ex *MergeExecutor) Exec(conn db.GPDBConnection) (sql.Result, error) {
	for i, step := range ex.steps {
		if result, err := conn.ExecSQLQuery(step); err != nil {
			return nil, err
		} else {
			ex.affected[i], _ = result.RowsAffected()
		}
	}
	switch ex.normalMode {
	case FastMode:
		{
			// fast mode
			// 0 INTO TEMP
			// 1 DELETE
			// 2 INSERT
			// 3 TRUNCATE
			return execResult(ex.affected[2]), nil
		}
	case FastModeUpsert:
		{
			// fast mode with upsert
			// 0 INTO TEMP
			// 1 UPSERT
			// 2 TRUNCATE
			return execResult(ex.affected[1]), nil
		}
	default:
		{
			// non fast mode
			// 0 INTO TEMP
			// 1 UPDATE
			// 2 INSERT
			// 3 DELETE
			// 4 TRUNCATE
			inserted := ex.affected[2]
			updated := ex.affected[1]
			return execResult(inserted + updated), nil
		}
	}
}

// Check simulates execution SQL and check for syntax error.
func (ex *MergeExecutor) Check(conn db.GPDBConnection) error {
	for _, step := range ex.steps {
		if step.IsDDL() {
			continue
		}
		if _, err := conn.ExplainSQLQuery(step); err != nil {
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

/*
 * Upsert can be supported only if we meet these conditions:
 * (1) GPDB version >= 7 (Postgres version >= 12.12)
 * (2) table access method is heap
 * (3) table contains a primary key or unique key
 */
func supportUpsert(conn db.GPDBConnection, destTable *db.TableExpression, match []string) bool {
	ver, _ := conn.GetGPDBVersion()
	if ver.Major < 7 {
		return false
	}

	schemaName, tableName := destTable.GetRawSchema(), destTable.GetRawName()
	tableStorage, _ := conn.GetTableStorage(schemaName, tableName)
	if tableStorage != db.StorageHeap {
		return false
	}

	/*
	 * CheckCombinePrimaryKeys and CheckCombineUniqueKeys will run such a time-consuming sql,
	 * so we prefer to run a mini sql when len(match) == 1.
	 * In fact, the result of conn.CheckPrimaryKey(schemaName, tableName, match[0]) and
	 * CheckCombinePrimaryKeys(schemaName, tableName, match) are the same when when len(match) == 1.
	 */
	var havePK, haveUK bool
	if len(match) == 1 {
		havePK, _ = conn.CheckPrimaryKey(schemaName, tableName, match[0])
		haveUK, _ = conn.CheckUniqueKey(schemaName, tableName, match[0])
	} else {
		havePK, _ = conn.CheckCombinePrimaryKeys(schemaName, tableName, match)
		haveUK, _ = conn.CheckCombineUniqueKeys(schemaName, tableName, match)
	}
	return havePK || haveUK
}
