package db

import (
	"context"
	"database/sql"

	"github.com/blang/semver"
)

type GPDBConnection interface {
	CheckFunctionExist(schemaName, funcName string, argTypes ...string) (bool, error)
	CheckTableExist(schemaName, tableName string) (bool, error)
	RenameTable(schemaName, oldTableName, newTableName string) error
	ListTable(schemaName string) ([]TableInfo, error)
	DescribeTable(schemaName, tableName string) ([]ColumnType, error)
	ListSchema() ([]SchemaInfo, error)
	CreateTable(tableName string, colDesc []ColumnDesc) (sql.Result, error)
	IsEmptyTable(schemaTable string) (bool, error)
	Close() error
	Begin() error
	Commit() error
	Rollback() error
	Exec(query string, args ...interface{}) (sql.Result, error)
	ExecSQLQuery(query SQLQuery) (sql.Result, error)
	ExplainSQLQuery(query SQLQuery) (sql.Result, error)
	Select(destination interface{}, query string, args ...interface{}) error
	Get(destination interface{}, query string, args ...interface{}) error
	Query(query string, args ...interface{}) (*sql.Rows, error)
	GetDBTime() (string, error)
	CreateExtension(extension string) error
	CreateExtensions() error
	GetGpfmtVersion() (string, error)
	GetDataflowVersion() (string, error)
	GetGPDBVersion() (*semver.Version, error)
	HasPersistentErrorLogSupport() (bool, error)
	GetExtTableInfo(schemaName, tableName string) (*ExtTableInfo, error)
	SetContext(ctx context.Context) error
	GetTableStorage(schemaName, tableName string) (storageType StorageType, err error)
	CheckUniqueKey(schemaName, tableName, uniqueColName string) (res bool, err error)
	CheckPrimaryKey(schemaName, tableName, primaryColName string) (res bool, err error)
	CheckCombineUniqueKeys(schemaName, tableName string, uniqueColNames []string) (res bool, err error)
	CheckCombinePrimaryKeys(schemaName, tableName string, primaryColNames []string) (res bool, err error)
	CurrentTempSchema() (string, error)
	ReadFile(filePath string) (string, error)
}

type ColumnType interface {
	Name() string
	Length() (length int64, ok bool)
	DecimalSize() (precision, scale int64, ok bool)
	Nullable() (nullable, ok bool)
	DatabaseTypeName() string
}
