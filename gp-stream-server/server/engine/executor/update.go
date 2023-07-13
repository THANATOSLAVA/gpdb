package executor

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"

	"github.com/pivotal/gp-stream-server/utils/db"
)

const (
	ErrUpdateInvalidForEmptyTable = "update operation is invalid for empty table: %s"
	ErrGenerateRandomNumbers      = "fail to generate random numbers %v"
	ErrCreateTmpTable             = "fail to create temp table %v"
)

// NewUpdateExecutor creates an UpdateExecutor instance
// updateMode: whether do update only or not.
// extparam: external table, target table, db connection.
// match: match column names, usually primary key of target table.
// update: update column names, columns to update if matched.
// condition: filter rows in update stage.
// filter: filter rows of input in insert temp stage.
// outputFilter: filter rows of output in insert temp stage.
func NewUpdateExecutor(conn db.GPDBConnection, targetTable, sourceTable *db.TableExpression, mapping Mapping, filter string, outputFilter string,
	match []string, update []string, order []string, condition string) (*SimpleExecutor, error) {
	if empty, _ := conn.IsEmptyTable(targetTable.String()); empty {
		return nil, fmt.Errorf(ErrUpdateInvalidForEmptyTable, targetTable)
	}

	tempTable, err := createTmpTable(conn, targetTable)
	if err != nil {
		return nil, err
	}
	intoTemp := createIntoTempQuery(sourceTable, tempTable, mapping, match, order, filter, outputFilter)
	normalUpdate := db.NewUpdateQuery(targetTable, tempTable, update, match, condition)
	truncate := db.NewTruncateQuery(tempTable)
	return NewSimpleExecutor(intoTemp, normalUpdate, truncate), nil
}

func createTmpTable(conn db.GPDBConnection, targetTable *db.TableExpression) (*db.TableExpression, error) {
	r := make([]byte, 16)
	if _, err := rand.Read(r); err != nil {
		return nil, fmt.Errorf(ErrGenerateRandomNumbers, err)
	}
	tempTable := db.NewTableExpression("", "gpsstmp_"+hex.EncodeToString(r))
	q := db.NewCreateTableLikeQuery(tempTable, targetTable, true)
	if _, err := conn.ExecSQLQuery(q); err != nil {
		return nil, fmt.Errorf(ErrCreateTmpTable, err)
	}
	return tempTable, nil
}
