package db

import (
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/blang/semver"
	version2 "github.com/pivotal/gp-stream-server/version"
	"github.com/pkg/errors"
)

var _ GPDBConnection = (*PseudoConnection)(nil)

type PseudoResult struct {
}

func (p PseudoResult) LastInsertId() (int64, error) {
	return 1, nil
}

func (p PseudoResult) RowsAffected() (int64, error) {
	return 1, nil
}

// PseudoConnection is a pseudo connection used for dry-run. SQL queries will be recorded in record slice.
// It contains a real database connection but only delegates read operations to it.
// Root is a structure to record DDL changes made by this connection, if a SQLQuery is a DDL query, it will not be
// delegated to the real database connection. Root will be updated according to the SQLQuery type.
type PseudoConnection struct {
	// connection is the real connection, but we should only delegate read operations to it
	connection GPDBConnection
	record     []string

	// root records ddl changes made by this connection
	root          map[string]*SchemaNode
	currentSchema string
}

func (pc *PseudoConnection) ListSchema() ([]SchemaInfo, error) {
	return pc.connection.ListSchema()
}

// SchemaNode represents a schema node in the tree
type SchemaNode struct {
	tables map[string]*TableNode
}

// TableNode represents a table node in the tree
type TableNode struct {
	columns map[string]*ColumnNode
	deleted bool
}

// ColumnNode represents a table node in the tree
type ColumnNode struct {
	deleted bool
}

// markDeleted changes table node status to deleted and clear its children.
func (t *TableNode) markDeleted() {
	t.deleted = true
	for k := range t.columns {
		delete(t.columns, k)
	}
}

// markDeleted changes table node status to undeleted
func (t *TableNode) markUndeleted() {
	t.deleted = false
}

// markDeleted changes column node status to undeleted
func (c *ColumnNode) markUndeleted() {
	c.deleted = false
}

func NewPseudoConnection() *PseudoConnection {
	return &PseudoConnection{root: map[string]*SchemaNode{}}
}

func (pc *PseudoConnection) GetAllRecords() []string {
	allRecords := make([]string, 0)
	for _, r := range pc.record {
		if strings.HasPrefix(r, "EXPLAIN") {
			continue
		}
		allRecords = append(allRecords, r)
	}
	return allRecords
}

func (pc *PseudoConnection) CheckFunctionExist(schemaName, funcName string, argTypes ...string) (bool, error) {
	return pc.connection.CheckFunctionExist(schemaName, funcName, argTypes...)
}

// CheckTableExist returns true if schemaName.tableName exists
// It will merge the result from real database connection and root tree
func (pc *PseudoConnection) CheckTableExist(schemaName, tableName string) (bool, error) {
	tableNode := pc.getTableNode(schemaName, tableName)
	if tableNode == nil {
		// table node not found from root, so delegate to real database connection
		return pc.connection.CheckTableExist(schemaName, tableName)
	} else {
		return !tableNode.deleted, nil
	}
}

func (pc *PseudoConnection) RenameTable(schema, oldTableName, newTableName string) error {
	oldTable := GetQuotedSchemaTable(schema, oldTableName)
	newTable := QuoteIdentifier(newTableName)
	query := fmt.Sprintf("ALTER TABLE %s RENAME TO %s", oldTable, newTable)
	pc.Append(query)

	// update root tree, mark old table to deleted and mark new table to undeleted
	pc.addTableNode(schema, oldTableName).markDeleted()
	pc.addTableNode(schema, newTableName).markUndeleted()
	return nil
}

func (pc *PseudoConnection) ListTable(schemaName string) ([]TableInfo, error) {
	tables, err := pc.connection.ListTable(schemaName)
	if err != nil {
		return nil, err
	}
	// we need to merge results from db and root tree
	schemaNode := pc.getSchemaNode(schemaName)
	if schemaNode == nil {
		return tables, nil
	}
	// merge results from read database connection and root
	return pc.mergeTables(tables, schemaNode.tables), nil
}

func (pc *PseudoConnection) DescribeTable(schemaName, tableName string) ([]ColumnType, error) {
	columns, err := pc.connection.DescribeTable(schemaName, tableName)
	if err != nil {
		return nil, err
	}
	// we need to merge results from db and root tree
	tableNode := pc.getTableNode(schemaName, tableName)
	if tableNode == nil {
		return columns, nil
	}
	return pc.mergeColumns(columns, tableNode.columns), nil
}

func (pc *PseudoConnection) CreateTable(tableName string, colDesc []ColumnDesc) (sql.Result, error) {
	query := GenerateCreateTableSQL(tableName, colDesc)
	if query != "" {
		pc.record = append(pc.record, query)
		return &PseudoResult{}, nil
	}
	return nil, errors.New(invalidColumnDesc)
}

func (pc *PseudoConnection) IsEmptyTable(schemaTable string) (bool, error) {
	return pc.connection.IsEmptyTable(schemaTable)
}

func (pc *PseudoConnection) GetTableStorage(schemaName, tableName string) (StorageType, error) {
	return pc.connection.GetTableStorage(schemaName, tableName)
}

func (pc *PseudoConnection) CheckPrimaryKey(schemaName, tableName, primaryColName string) (bool, error) {
	return pc.connection.CheckPrimaryKey(schemaName, tableName, primaryColName)
}

func (pc *PseudoConnection) CheckUniqueKey(schemaName, tableName, uniqueColName string) (bool, error) {
	return pc.connection.CheckUniqueKey(schemaName, tableName, uniqueColName)
}

func (pc *PseudoConnection) CheckCombinePrimaryKeys(schemaName, tableName string, primayrColNames []string) (bool, error) {
	return pc.connection.CheckCombinePrimaryKeys(schemaName, tableName, primayrColNames)
}

func (pc *PseudoConnection) CheckCombineUniqueKeys(schemaName, tableName string, uniqueColNames []string) (bool, error) {
	return pc.connection.CheckCombineUniqueKeys(schemaName, tableName, uniqueColNames)
}

func (pc *PseudoConnection) Close() error {
	return pc.connection.Close()
}

func (pc *PseudoConnection) Begin() error {
	pc.Append("BEGIN")
	return nil
}

func (pc *PseudoConnection) Commit() error {
	pc.Append("COMMIT")
	return nil
}

func (pc *PseudoConnection) Rollback() error {
	pc.Append("ROLLBACK")
	return nil
}

func (pc *PseudoConnection) Exec(query string, _ ...interface{}) (sql.Result, error) {
	pc.record = append(pc.record, query)
	return &PseudoResult{}, nil
}

func (pc *PseudoConnection) ExecSQLQuery(query SQLQuery) (sql.Result, error) {
	switch q := query.(type) {
	case *AddColumnQuery:
		for _, c := range q.columns {
			pc.addColumnNode(q.table.GetRawSchema(), q.table.GetRawName(), c.name.String()).markUndeleted()
		}
	case *CreateExternalTableQuery:
		if columns, err := pc.describeExternalTable(q); err != nil {
			return nil, err
		} else {
			pc.addTableNode(q.table.GetRawSchema(), q.table.GetRawName()).markUndeleted()
			for _, c := range columns {
				pc.addColumnNode(q.table.GetRawSchema(), q.table.GetRawName(), c).markUndeleted()
			}
		}
	case *CreateTableQuery:
		if columns, err := pc.DescribeTable(q.like.GetRawSchema(), q.like.GetRawName()); err != nil {
			return nil, err
		} else {
			pc.addTableNode(q.table.GetRawSchema(), q.table.GetRawName()).markUndeleted()
			for _, c := range columns {
				pc.addColumnNode(q.table.GetRawSchema(), q.table.GetRawName(), c.Name()).markUndeleted()
			}
		}
	case *DropTableQuery:
		pc.addTableNode(q.table.GetRawSchema(), q.table.GetRawName()).markDeleted()
	}
	return pc.Exec(query.Construct())
}

func (pc *PseudoConnection) ExplainSQLQuery(_ SQLQuery) (sql.Result, error) {
	// don't record any explain queries
	return &PseudoResult{}, nil
}

func (pc *PseudoConnection) Select(destination interface{}, query string, args ...interface{}) error {
	pc.Append(query)
	return pc.connection.Select(destination, query, args...)
}

func (pc *PseudoConnection) Get(destination interface{}, query string, args ...interface{}) error {
	pc.Append(query)
	return pc.connection.Get(destination, query, args...)
}

func (pc *PseudoConnection) Query(query string, args ...interface{}) (*sql.Rows, error) {
	pc.record = append(pc.record, query)
	return pc.connection.Query(query, args...)
}

func (pc *PseudoConnection) GetDBTime() (string, error) {
	return pc.connection.GetDBTime()
}

func (pc *PseudoConnection) CreateExtension(extension string) error {
	if len(extension) == 0 {
		return errors.New(ExtensionNameRequired)
	}
	pc.Append("CREATE EXTENSION IF NOT EXISTS %s", extension)
	return nil
}

func (pc *PseudoConnection) CreateExtensions() error {
	for _, extension := range extensions {
		if err := pc.CreateExtension(extension); err != nil {
			return err
		}
	}
	return nil
}

func (pc *PseudoConnection) GetGpfmtVersion() (version string, err error) {
	pc.Append("SELECT gpfmt_version FROM gpfmt_version()")
	return version2.GetBuildTag(), nil
}

func (pc *PseudoConnection) GetDataflowVersion() (version string, err error) {
	pc.Append("SELECT dataflow_version FROM dataflow_version()")
	return version2.GetBuildTag(), nil
}

func (pc *PseudoConnection) GetGPDBVersion() (*semver.Version, error) {
	return pc.connection.GetGPDBVersion()
}

func (pc *PseudoConnection) HasPersistentErrorLogSupport() (bool, error) {
	return pc.connection.HasPersistentErrorLogSupport()
}

func (pc *PseudoConnection) GetExtTableInfo(schemaName, tableName string) (*ExtTableInfo, error) {
	return pc.connection.GetExtTableInfo(schemaName, tableName)
}

func (pc *PseudoConnection) SetContext(ctx context.Context) error {
	return pc.connection.SetContext(ctx)
}

func (pc *PseudoConnection) CurrentTempSchema() (string, error) {
	return pc.connection.CurrentTempSchema()
}

func (pc *PseudoConnection) ReadFile(filePath string) (string, error) {
	return pc.connection.ReadFile(filePath)
}

func (pc *PseudoConnection) ToString() string {
	extensionQueries := make([]string, 0)
	manualInputQueries := make([]string, 0)
	checkErrorQueries := make([]string, 0)
	batchFailedQuery := make([]string, 0)
	prepareSqls := make([]string, 0)
	teardownSqls := make([]string, 0)
	queries := make([]string, 0)

	for _, record := range pc.GetAllRecords() {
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

func (pc *PseudoConnection) Append(format string, args ...interface{}) {
	pc.record = append(pc.record, fmt.Sprintf(strings.Replace(format, `%22`, `%%22`, -1), args...))
}

func (pc *PseudoConnection) SetConnection(connection GPDBConnection) error {
	result := make([]string, 0)
	if err := connection.Select(&result, "SELECT CURRENT_SCHEMA;"); err != nil {
		return err
	}
	if len(result) != 1 {
		return errors.Errorf("'SELECT CURRENT_SCHEMA;' returns unexpected results: %v", result)
	}
	pc.currentSchema = result[0]
	pc.connection = connection
	return nil
}

func (pc *PseudoConnection) addSchemaNode(schemaName string) *SchemaNode {
	schemaName = strings.ToLower(schemaName)
	if schemaName == "" {
		schemaName = pc.currentSchema
	}
	schemaNode := pc.getSchemaNode(schemaName)
	if schemaNode != nil {
		return schemaNode
	}
	schemaNode = &SchemaNode{tables: map[string]*TableNode{}}
	pc.root[schemaName] = schemaNode
	return schemaNode
}

func (pc *PseudoConnection) addTableNode(schemaName, tableName string) *TableNode {
	schemaName = strings.ToLower(schemaName)
	if schemaName == "" {
		schemaName = pc.currentSchema
	}
	tableName = strings.ToLower(tableName)
	tableNode := pc.getTableNode(schemaName, tableName)
	if tableNode != nil {
		return tableNode
	}
	tableNode = &TableNode{columns: map[string]*ColumnNode{}, deleted: false}
	schemaNode := pc.addSchemaNode(schemaName)
	schemaNode.tables[tableName] = tableNode
	return tableNode
}

func (pc *PseudoConnection) addColumnNode(schemaName, tableName, columnName string) *ColumnNode {
	schemaName = strings.ToLower(schemaName)
	if schemaName == "" {
		schemaName = pc.currentSchema
	}
	tableName = strings.ToLower(tableName)
	columnName = strings.ToLower(columnName)
	columnNode := pc.getColumnNode(schemaName, tableName, columnName)
	if columnNode != nil {
		return columnNode
	}
	columnNode = &ColumnNode{deleted: false}
	tableNode := pc.addTableNode(schemaName, tableName)
	tableNode.columns[columnName] = columnNode
	return columnNode
}

func (pc *PseudoConnection) getSchemaNode(schemaName string) *SchemaNode {
	schemaName = strings.ToLower(schemaName)
	if schemaName == "" {
		schemaName = pc.currentSchema
	}
	if schemaNode, ok := pc.root[schemaName]; ok {
		return schemaNode
	} else {
		// schema not exists
		return nil
	}
}

func (pc *PseudoConnection) getTableNode(schemaName, tableName string) *TableNode {
	schemaName = strings.ToLower(schemaName)
	if schemaName == "" {
		schemaName = pc.currentSchema
	}
	tableName = strings.ToLower(tableName)
	schemaNode := pc.getSchemaNode(schemaName)
	if schemaNode == nil {
		return nil
	}
	if tableNode, ok := schemaNode.tables[tableName]; ok {
		return tableNode
	} else {
		// table not exists
		return nil
	}
}

func (pc *PseudoConnection) getColumnNode(schemaName, tableName, columnName string) *ColumnNode {
	schemaName = strings.ToLower(schemaName)
	if schemaName == "" {
		schemaName = pc.currentSchema
	}
	tableName = strings.ToLower(tableName)
	columnName = strings.ToLower(columnName)
	tableNode := pc.getTableNode(schemaName, tableName)
	if tableNode == nil {
		return nil
	}
	if columnNode, ok := tableNode.columns[columnName]; ok {
		return columnNode
	} else {
		// column not exists
		return nil
	}
}

// mergeTables merges the result from lowerLayer(real database connection) and upperLayer(root)
// It's similar with docker multi layer file system more or less. Root can be seen as a writable layer.
// If a table is contained in lowerLayer, and no table node is contained in upperLayer, it'll be included in final result;
// If a table is not contained in lowerLayer, and table node with undeleted status is contained in upperLayer, it'll be included in final result too;
// If a table is contained in lowerLayer, and table node with deleted status is contained in upperLayer, it'll not be included in final result;
func (pc *PseudoConnection) mergeTables(lowerLayer []TableInfo, upperLayer map[string]*TableNode) []TableInfo {
	var result []TableInfo
	set := map[string]struct{}{}
	for _, table := range lowerLayer {
		tableName := strings.ToLower(table.Name)
		if up, ok := upperLayer[tableName]; ok {
			// if table in lower layer exists in upper layer too and marked deleted in upper layer
			// then the table is treated as deleted
			if up.deleted {
				continue
			}
		} else {
			set[tableName] = struct{}{}
			result = append(result, table)
		}
	}

	// add all tables added in upper layer (but exclude duplicate tables)
	for tableName, up := range upperLayer {
		if _, ok := set[tableName]; !ok {
			if !up.deleted {
				result = append(result, TableInfo{Name: tableName})
			}
		}
	}
	return result
}

// mergeColumns merges the result from lowerLayer(real database connection) and upperLayer(root)
// It is similar with mergeTables
func (pc *PseudoConnection) mergeColumns(lowerLayer []ColumnType, upperLayer map[string]*ColumnNode) []ColumnType {
	var result []ColumnType
	set := map[string]struct{}{}
	for _, column := range lowerLayer {
		columnName := strings.ToLower(column.Name())
		if up, ok := upperLayer[columnName]; ok {
			// if column in lower layer exists in upper layer too and marked deleted in upper layer
			// then the column is treated as deleted
			if up.deleted {
				continue
			}
		} else {
			set[columnName] = struct{}{}
			result = append(result, column)
		}
	}

	// add all columns added in upper layer (but exclude duplicate tables)
	for columnName, up := range upperLayer {
		if _, ok := set[columnName]; !ok {
			if !up.deleted {
				result = append(result, ColumnAttribute{ColumnName: columnName})
			}
		}
	}
	return result
}

// describeExternalTable returns all column names from CreateExternalTableQuery
// If the query has the format like: "create external table t (like s) ...", the function will return columns of s;
// If the query has the format like: "create external table t (key bytea, value json, meta json) ...",
// the function will extract columns from tableElementList string
func (pc *PseudoConnection) describeExternalTable(q *CreateExternalTableQuery) ([]string, error) {
	var names []string
	like := q.GetLike()
	if like != nil {
		// we should get column list from "like" table
		if columns, err := pc.DescribeTable(like.GetRawSchema(), like.GetRawName()); err != nil {
			return names, err
		} else {
			for _, c := range columns {
				names = append(names, c.Name())
			}
		}
	} else {
		// we should get column list from tableElementList, e.g. key bytea, value json, meta json
		for _, c := range q.columns {
			names = append(names, c.Name)
		}
	}
	return names, nil
}
