package db

import (
	"bytes"
	"database/sql"
	"fmt"
	"strings"

	version2 "github.com/pivotal/gp-stream-server/version"
	"github.com/pkg/errors"
)

type PseudoResult struct {
}

func (p PseudoResult) LastInsertId() (int64, error) {
	return 1, nil
}

func (p PseudoResult) RowsAffected() (int64, error) {
	return 1, nil
}

type PseudoDB struct {
	*GPDBConnectionImpl
	record []string
}

func NewPseudoDB() *PseudoDB {
	return &PseudoDB{}
}

func (pdb *PseudoDB) GetAllRecords() []string {
	allRecords := make([]string, 0)
	for _, r := range pdb.record {
		if strings.HasPrefix(r, "EXPLAIN") {
			continue
		}
		allRecords = append(allRecords, r)
	}
	return allRecords
}

func (pdb *PseudoDB) Exec(query string, args ...interface{}) (sql.Result, error) {
	pdb.Append(query)
	return &PseudoResult{}, nil
}

func (pdb *PseudoDB) Select(destination interface{}, query string, args ...interface{}) error {
	pdb.Append(query)
	return pdb.GPDBConnectionImpl.Select(destination, query, args...)
}

func (pdb *PseudoDB) Get(destination interface{}, query string, args ...interface{}) error {
	pdb.Append(query)
	return pdb.GPDBConnectionImpl.Get(destination, query, args...)
}

func (pdb *PseudoDB) Query(query string, args ...interface{}) (*sql.Rows, error) {
	pdb.Append(query)
	return pdb.GPDBConnectionImpl.Query(query, args...)
}

func (pdb *PseudoDB) Append(format string, args ...interface{}) {
	pdb.record = append(pdb.record, fmt.Sprintf(strings.Replace(format, `%22`, `%%22`, -1), args...))
}

func (pdb *PseudoDB) CreateExtension(extension string) error {
	if len(extension) == 0 {
		return errors.New(ExtensionNameRequired)
	}
	pdb.Append("CREATE EXTENSION IF NOT EXISTS %s", extension)
	return nil
}

func (pdb *PseudoDB) RenameTable(schema, oldTableName, newTableName string) error {
	oldTable := GetQuotedSchemaTable(schema, oldTableName)
	newTable := QuoteIdentifier(newTableName)
	query := fmt.Sprintf("ALTER TABLE %s RENAME TO %s", oldTable, newTable)
	pdb.Append(query)
	return nil
}

func (pdb *PseudoDB) CreateTable(tableName string, colDesc []ColumnDesc) (sql.Result, error) {
	query := GenerateCreateTableSQL(tableName, colDesc)
	if query != "" {
		pdb.Append(query)
		return &PseudoResult{}, nil
	}
	return nil, errors.New(invalidColumnDesc)
}

func (pdb *PseudoDB) GetGpfmtVersion() (version string, err error) {
	pdb.Append("SELECT gpfmt_version FROM gpfmt_version()")
	return version2.GetBuildTag(), nil
}

func (pdb *PseudoDB) GetDataflowVersion() (version string, err error) {
	pdb.Append("SELECT dataflow_version FROM dataflow_version()")
	return version2.GetBuildTag(), nil
}

func (pdb *PseudoDB) Begin() error {
	pdb.Append("BEGIN")
	return nil
}

func (pdb *PseudoDB) Commit() error {
	pdb.Append("COMMIT")
	return nil
}

func (pdb *PseudoDB) Rollback() error {
	pdb.Append("ROLLBACK")
	return nil
}

func (pdb *PseudoDB) ToString() string {
	extensionQueries := make([]string, 0)
	manualInputQueries := make([]string, 0)
	checkErrorQueries := make([]string, 0)
	batchFailedQuery := make([]string, 0)
	prepareSqls := make([]string, 0)
	teardownSqls := make([]string, 0)
	queries := make([]string, 0)

	for _, record := range pdb.GetAllRecords() {
		r := strings.ToLower(record)
		switch {
		case strings.Contains(r, "create extension") ||
			strings.Contains(r, "select dataflow_version") ||
			strings.Contains(r, "select gpfmt_version"):
			extensionQueries = append(extensionQueries, record)
		case strings.Contains(r, "tracking table name") ||
			strings.Contains(r, "progress log file name"):
			manualInputQueries = append(manualInputQueries, record)
		case strings.Contains(r, "error sql query") ||
			strings.Contains(r, "clean up error table"):
			checkErrorQueries = append(checkErrorQueries, record)
		case strings.Contains(r, "get failing batch query"):
			batchFailedQuery = append(batchFailedQuery, record)
		case strings.Contains(r, "prepare sql"):
			prepareSqls = append(prepareSqls, record)
		case strings.Contains(r, "teardown sql"):
			teardownSqls = append(teardownSqls, record)
		default:
			queries = append(queries, record)
		}
	}
	buffer := bytes.Buffer{}
	for _, query := range manualInputQueries {
		buffer.WriteString(fmt.Sprintf("%s\n", query))
	}

	buffer.WriteString("\nExtension version checking:\n")
	for _, query := range extensionQueries {
		buffer.WriteString(fmt.Sprintf("    %s;\n", query))
	}

	if len(prepareSqls) > 0 {
		buffer.WriteString("\nPrepare task statement:\n")
		for _, query := range prepareSqls {
			buffer.WriteString(fmt.Sprintf("    %s\n", query))
		}
	}

	buffer.WriteString("\nSQL of job:\n")
	for index, query := range queries {
		buffer.WriteString(fmt.Sprintf("%d.\n    %s;\n", index+1, query))
	}

	if len(teardownSqls) > 0 {
		buffer.WriteString("\nTeardown task statment:\n")
		for _, query := range teardownSqls {
			buffer.WriteString(fmt.Sprintf("    %s\n", query))
		}
	}

	buffer.WriteString("\n\nCheck format error:\n")
	for _, query := range checkErrorQueries {
		buffer.WriteString(fmt.Sprintf("    %s;\n", query))
	}

	buffer.WriteString("\n\nCheck failed batch with expression error:\n")
	for _, query := range batchFailedQuery {
		buffer.WriteString(fmt.Sprintf("    %s;\n", query))
	}

	return buffer.String()
}
