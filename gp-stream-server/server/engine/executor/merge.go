package executor

import (
	"database/sql"
	"fmt"
	"os"
	"strconv"

	"github.com/blang/semver"
	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/utils/db"
	"github.com/pivotal/gp-stream-server/utils/util"
)

const (
	_deleteConditionColumn = "gpss_delete_condition"
	// _envDisableUpsert indicates if user wants to disable upsert mode explicitly, this leaves a workaround
	// if there are some unexpected problems when using upsert...
	_envDisableUpsert = "GPSS_DISABLE_UPSERT"
)

type mergeMode int

/*
 * MergeExecutor.normalMode
 * = 0 means normal mode = non fast mode
 * = 1 means fast mode
 * = 2 means fast mode with upsert
 */
const (
	NormalMode mergeMode = 0
	FastMode   mergeMode = 1
	UpsertMode mergeMode = 2
)

func (mm mergeMode) affectedRows(steps []int64) int64 {
	switch mm {
	case NormalMode:
		// normal mode
		// 0 INTO TEMP
		// 1 UPDATE
		// 2 INSERT
		// 3 DELETE
		// 4 TRUNCATE
		return steps[1] + steps[2]
	case FastMode:
		// fast mode
		// 0 INTO TEMP
		// 1 DELETE
		// 2 INSERT
		// 3 TRUNCATE
		return steps[2]
	case UpsertMode:
		// fast mode with upsert
		// 0 INTO TEMP
		// 1 UPSERT
		// 2 DELETE
		// 3 TRUNCATE
		return steps[1]
	}
	return 0
}

// MergeExecutor ingests data in merge(upsert) mode.
// Users choose MATCH_COLUMNS and UPDATE_COLUMNS and ORDER_COLUMNS optionally.
// It's conceptually similar to UPSERT in other db systems:
// if row exists in target table update fields, otherwise insert whole row.
//
// For each batch of data, there can be multiple rows matching the same row in
// target table. If ORDER_COLUMNS is not specified, the result is non-deterministic.
// For serious use cases like CDC, we sort the data using ORDER_COLUMNS and
// choose the row with the biggest value.

type MergeExecutor struct {
	tempTable *db.TableExpression

	steps    []db.SQLQuery
	affected []int64
	mode     mergeMode
}

// NewMergeExecutor creates a MergeExecutor instance.
// match: match column names, usually primary key of target table.
// update: update column names, columns to update if matched.
// order: order column names, used with MATCH_COLUMNS together to decide latest row.
// insert: target column name, usually all columns of target table.
// ext: external table column names, with mapping applied.
// condition: filter rows in update stage.
// inputFilter: filter rows of input in insert temp stage.
// outputFilter: filter rows of output in insert temp stage.
func NewMergeExecutor(conn db.GPDBConnection, targetTable, sourceTable *db.TableExpression, mapping Mapping, inputFilter string, outputFilter string,
	match []string, update []string, order []string, updateCondition, deleteCondition string) (*MergeExecutor, error) {
	tempTable := db.NewTempTableExpression()
	if _, err := conn.ExecSQLQuery(db.NewCreateTableLikeQuery(tempTable, targetTable, true)); err != nil {
		return nil, fmt.Errorf("fail to create temp table %v", err)
	}

	// note: targetColumns contains columns of target table, it doesn't contain column gpss_delete_condition
	// gpss_delete_condition is a column of temp table
	targetColumns := mapping.ToTargetColumns("")
	if deleteCondition != "" {
		condition := db.NewColumnExpression(_deleteConditionColumn, "boolean")
		if _, err := conn.ExecSQLQuery(db.NewAddColumnQuery(tempTable, condition)); err != nil {
			return nil, fmt.Errorf("fail to alter temp table %v", err)
		}
		// now mapping contains column gpss_delete_condition
		mapping.AddMapping(_deleteConditionColumn, deleteCondition)
	}

	var (
		mode               mergeMode
		updateAllColumns   = len(update) == 0
		hasUpdateCondition = len(updateCondition) > 0
	)
	mode = chooseMergeMode(conn, targetTable, match, updateAllColumns, hasUpdateCondition)
	if !updateAllColumns {
		// Ensure order column also exists in update column
		set := make(map[string]struct{})
		for _, c := range update {
			set[c] = struct{}{}
		}
		for _, c := range order {
			if _, ok := set[c]; !ok && mapping.IsTargetMapped(c) {
				set[c] = struct{}{}
				update = append(update, c)
			}
		}
	}

	var steps []db.SQLQuery
	// note: this mapping may already contain column gpss_delete_condition
	steps = append(steps, createIntoTempQuery(sourceTable, tempTable, mapping, match, order, inputFilter, outputFilter))

	switch mode {
	case NormalMode:
		normalUpdate := db.NewUpdateQuery(targetTable, tempTable, update, match, updateCondition)
		steps = append(steps, normalUpdate)

		normalInsert := createNormalModeInsertQuery(targetTable, tempTable, targetColumns, match)
		steps = append(steps, normalInsert)

		if deleteCondition != "" {
			normalDelete := createDeleteTargetQuery(targetTable, tempTable, match, true)
			steps = append(steps, normalDelete)
		}
	case FastMode:
		// fast merge mode, all columns will be merged.
		// just delete all match rows no matter if the row satisfies deleteCondition
		fastDelete := createDeleteTargetQuery(targetTable, tempTable, match, false)
		steps = append(steps, fastDelete)

		// only insert rows that doesn't satisfy deleteCondition
		fastInsert := createFastModeInsertQuery(targetTable, tempTable, targetColumns, deleteCondition)
		steps = append(steps, fastInsert)
	case UpsertMode:
		if updateAllColumns {
			// if len(update) is 0, we should get all columns from mapping,
			// but the columns from mapping may contain _deleteConditionColumn, we shouldn't add it to update columns
			// because _deleteConditionColumn doesn't exist in target table
			for _, expression := range mapping.ToTargetColumns("") {
				if s := expression.String(); s != _deleteConditionColumn {
					update = append(update, s)
				}
			}
		}
		/*
		 * diff matches from all update cols
		 *
		 * (1) INSERT INTO tbl (a, b) SELECT * FROM tbl_tmp ON CONFLICT (a) DO UPDATE SET b = EXCLUDED.b;
		 * (2) INSERT INTO tbl (a, b) SELECT * FROM tbl_tmp ON CONFLICT (a) DO UPDATE SET a = EXCLUDED.a, b = EXCLUDED.b;
		 * SQL-(1) is correct, SQL-(2) will error out because CONFLICT and UPDATE SET operate the same column,
		 * so we need to diff matches out from all cols
		 */
		update = util.DiffStrings(update, match)
		upsert := db.NewUpsertQuery(targetTable, targetColumns, db.NewSelectQueryFromTable(targetColumns, tempTable, nil), update, match)
		steps = append(steps, upsert)
		if deleteCondition != "" {
			normalDelete := createDeleteTargetQuery(targetTable, tempTable, match, true)
			steps = append(steps, normalDelete)
		}
	}

	truncate := db.NewTruncateQuery(tempTable)
	steps = append(steps, truncate)
	return &MergeExecutor{
		steps:     steps,
		affected:  make([]int64, len(steps)),
		tempTable: tempTable,
		mode:      mode,
	}, nil
}

// Construct insert into temp table query, apply filter and remove duplicates
// INSERT INTO gpsstmp_xxxx SELECT columns (
// SELECT columns, row_number() OVER (PARTITION BY match ORDER BY order) AS gpss_rank
// FROM (SELECT mapping FROM source AS ext WHERE filter) ext
// ) ext WHERE ext.gpss_rank = 1
func createIntoTempQuery(sourceTable, tempTable *db.TableExpression, mapping Mapping, match, orderExpressions []string, inputFilter string, outputFilter string) *db.InsertQuery {
	const sourceAlias, rankAlias, rowNumberFunc = "ext", "gpss_rank", "row_number"
	// ext.gpss_rank = 1
	rankFilterExpression := db.SimpleExpression(fmt.Sprintf("%s.%s = 1", sourceAlias, rankAlias))
	columnsWithAlias := mapping.ToTargetColumns(sourceAlias)
	columnsWithoutAlias := mapping.ToTargetColumns("")

	orderColumns := parseOrderExpressionsToOrderColumns(mapping, orderExpressions)

	selectSource := mapping.ToSelectQuery(sourceTable, true, true, inputFilter, outputFilter).WithAlias(sourceAlias)
	rankColumn := db.NewAliasExpression(NewWindowFunctionExpression(rowNumberFunc, db.ToNames(match), db.ToNames(orderColumns)), rankAlias)
	selectRank := db.NewSelectQueryFromSubQuery(append(columnsWithAlias, rankColumn), selectSource).WithAlias(sourceAlias)
	selectFiltered := db.NewSelectQueryFromSubQuery(columnsWithAlias, selectRank, rankFilterExpression)
	return db.NewInsertQuery(tempTable, columnsWithoutAlias, selectFiltered)
}

func parseOrderExpressionsToOrderColumns(mapping Mapping, orderExpressions []string) []string {
	var orderColumns = make([]string, 0, len(orderExpressions))
	for _, orderExpression := range orderExpressions {
		if mapping.IsTargetMapped(orderExpression) {
			// the expression is a single column
			orderColumns = append(orderColumns, orderExpression)
		} else {
			// the expression is not a column, we should find the temp column it maps to
			orderColumns = append(orderColumns, TempColumn(orderExpression))
		}
	}
	return orderColumns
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
func createDeleteTargetQuery(targetTable, tempTable *db.TableExpression, match []string, needDeleteCondition bool) *db.DeleteQuery {
	conditions := make([]db.Expression, len(match))
	matchExpressions := db.ToNames(match)
	leftAlias := "dest"
	rightAlias := "tmp"
	for i, name := range matchExpressions {
		left := db.NewPrefixNameExpression(name, leftAlias)
		right := db.NewPrefixNameExpression(name, rightAlias)
		conditions[i] = db.NewEqualExpression(left, right)
	}
	if needDeleteCondition {
		deleteCondition := db.SimpleExpression(_deleteConditionColumn)
		matchExpressions = append(matchExpressions, deleteCondition)
		conditions = append(conditions, db.NewPrefixNameExpression(deleteCondition, rightAlias))
	}

	selectTempTable := db.NewSelectQueryFromTable(matchExpressions, tempTable, nil)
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

	matchExpressions := db.ToNames(match)
	for i, c := range matchExpressions {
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

func createFastModeInsertQuery(targetTable, tempTable *db.TableExpression, targetColumns []db.Expression, deleteCondition string) db.SQLQuery {
	var conditions []db.Expression
	if len(deleteCondition) > 0 {
		conditions = append(conditions, db.SimpleExpression("NOT "+_deleteConditionColumn))
	}
	from := db.NewSelectQueryFromTable(targetColumns, tempTable, conditions)
	return db.NewInsertQuery(targetTable, targetColumns, from)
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
	rows := ex.mode.affectedRows(ex.affected)
	return execResult(rows), nil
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

// chooseMergeMode will choose the proper merge mode for current executor
func chooseMergeMode(conn db.GPDBConnection, destTable *db.TableExpression, keys []string, updateAllColumns, hasUpdateCondition bool) mergeMode {
	var (
		s             = os.Getenv(_envDisableUpsert)
		disableUpsert bool
	)
	disableUpsert, _ = strconv.ParseBool(s)
	// there are several requirements to meet if we want to use upsert
	// 1.GPSS_DISABLE_UPSERT is unset or false, that means customer doesn't disable upsert explicitly
	// 2.UPDATE_CONDITION is not specified, it's hard to implement UPDATE_CONDITION now with upsert
	// e.g. insert into t1 select * from t2 on conflict(id) do update set name=excluded.name,
	// if UPDATE_CONDITION is length(name)<10, we can't just append it to the sql simply,
	// because it will report error: ERROR:  column reference "name" is ambiguous,
	// we must append length(t1.name)<10 instead.
	// so if we want to implement it ideally, we must analyse the UPDATE_CONDITION clause and recognize the column refs,
	// and add table alias to column. It is quite complex work now.
	// 3.upsert is supported
	if !disableUpsert && !hasUpdateCondition && IsUpsertSupported(conn, destTable, keys) {
		// only when upsert is not disabled and upsert is supported, select upsert mode
		return UpsertMode
	}

	// if all columns need to be updated, then we can use fast mode: delete the row entirely and insert the row
	if updateAllColumns {
		return FastMode
	} else {
		return NormalMode
	}
}

// IsUpsertSupported returns true if upsert is supported for current connection and table
// Upsert can be supported only if we meet these conditions:
// (1) GPDB version >= 7 (Postgres version >= 12.12)
// (2) table access method is heap
// (3) table contains a primary key or unique key
func IsUpsertSupported(conn db.GPDBConnection, destTable *db.TableExpression, keys []string) bool {
	var (
		version      *semver.Version
		schema       = destTable.GetRawSchema()
		table        = destTable.GetRawName()
		tableStorage db.StorageType
		logger       = gpss.Glogger
		err          error
	)
	if ci, ok := conn.(*db.GPDBConnectionImpl); ok && ci.GetLogger() != nil {
		logger = ci.GetLogger()
	}
	defer func() {
		if err != nil {
			logger.Errorf("error when check if upsert is supported, err: %v", err)
		}
	}()
	if version, err = conn.GetGPDBVersion(); err != nil {
		return false
	}
	if version.Major < 7 {
		logger.Infof("upsert is not supported for %s.%s because version: %d < 7", schema, table, version.Major)
		return false
	}

	if tableStorage, err = conn.GetTableStorage(schema, table); err != nil {
		return false
	}
	if tableStorage != db.StorageHeap {
		logger.Infof("upsert is not supported for %s.%s because table storage is %s", schema, table, tableStorage)
		return false
	}
	/*
	 * CheckCombinePrimaryKeys and CheckCombineUniqueKeys will run such a time-consuming sql,
	 * so we prefer to run a mini sql when len(keys) == 1.
	 * In fact, the result of conn.CheckPrimaryKey(schemaName, tableName, keys[0]) and
	 * CheckCombinePrimaryKeys(schemaName, tableName, keys) are the same when when len(keys) == 1.
	 */
	var (
		havePK bool
		haveUK bool
	)
	if len(keys) == 1 {
		if havePK, err = conn.CheckPrimaryKey(schema, table, keys[0]); err != nil {
			return false
		}
		if haveUK, err = conn.CheckUniqueKey(schema, table, keys[0]); err != nil {
			return false
		}
	} else {
		if havePK, err = conn.CheckCombinePrimaryKeys(schema, table, keys); err != nil {
			return false
		}
		if haveUK, err = conn.CheckCombineUniqueKeys(schema, table, keys); err != nil {
			return false
		}
	}
	if havePK || haveUK {
		return true
	}
	logger.Infof("upsert is not supported for %s.%s because no primary/unique keys match the columns", schema, table)
	return false
}
