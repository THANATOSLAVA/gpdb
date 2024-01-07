package executor

import (
	"errors"
	"fmt"
	"strings"

	pgQuery "github.com/pganalyze/pg_query_go/v4"
	"github.com/pivotal/gp-stream-server/utils/db"
)

const _sourceTablePlaceholder = "TABLE @source_table@"

var (
	_errMissingValidPlaceholder                = errors.New("missing valid placeholder")
	_errIllegalClauseAfterReplacingPlaceholder = errors.New("illegal sql clause after replacing placeholder")
)

// NewCustomExecutor creates custom executor instance.
// targetTable: the table where records are going to be inserted
// sourceTable: the table where records come from
// sql: a custom sql to indicate how to query data from source table
// columns: columns returned by sql
func NewCustomExecutor(targetTable, sourceTable *db.TableExpression, sql string, columns []string) (*SimpleExecutor, error) {
	var err error
	if sql, err = replaceSourceTable(sql, sourceTable.String()); err != nil {
		return nil, err
	}
	query := db.NewInsertQuery(targetTable, toExpressions(columns), db.SimpleQuery(sql))
	sql = query.Construct()
	if _, err = pgQuery.Parse(sql); err != nil {
		err = fmt.Errorf("%w, sql: %s, err: %v", _errIllegalClauseAfterReplacingPlaceholder, sql, err)
	}
	return NewSimpleExecutor(query), err
}

// replaceSourceTable will replace the placeholder "TABLE @source_table@"
func replaceSourceTable(sql, sourceTable string) (string, error) {
	var (
		parts                  []string
		placeholderIndexes     []int
		scanResult             *pgQuery.ScanResult
		reservedKeywordIndexes = map[int]struct{}{}
		replaced               bool
		err                    error
	)

	parts = strings.Split(sql, _sourceTablePlaceholder)
	if len(parts) == 1 {
		// sql doesn't contain placeholder
		return sql, _errMissingValidPlaceholder
	}
	// if there are 3 parts, there should be 2 placeholders
	// abc TABLE @source_table@ pq TABLE @source_table@ xyz
	for i, index := 0, 0; i < len(parts)-1; i++ {
		index += len(parts[i])
		placeholderIndexes = append(placeholderIndexes, index)
		index += len(_sourceTablePlaceholder)
	}

	if scanResult, err = pgQuery.Scan(sql); err != nil {
		return sql, err
	}
	for _, token := range scanResult.Tokens {
		// "TABLE" must be a reserved keyword if we are able to replace it
		if token.KeywordKind == pgQuery.KeywordKind_RESERVED_KEYWORD {
			reservedKeywordIndexes[int(token.Start)] = struct{}{}
		}
	}

	// join all parts and placeholders
	var sb strings.Builder
	sb.WriteString(parts[0])
	for i := 0; i < len(placeholderIndexes); i++ {
		if _, ok := reservedKeywordIndexes[placeholderIndexes[i]]; ok {
			sb.WriteString("TABLE " + sourceTable)
			replaced = true
		} else {
			// TABLE is not recognized as a reserved keyword, so don't replace it
			sb.WriteString(_sourceTablePlaceholder)
		}
		sb.WriteString(parts[i+1])
	}
	// not able to replace any placeholder
	if !replaced {
		return sql, _errMissingValidPlaceholder
	}
	return sb.String(), nil
}

// toExpressions will parse string columns to expressions
func toExpressions(columns []string) []db.Expression {
	var expressions []db.Expression
	for _, column := range columns {
		expressions = append(expressions, db.NameExpression(column))
	}
	return expressions
}
