package controller

import (
	"fmt"
	"log"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
	"github.com/pivotal/gp-stream-server/server/controller/executor"
	"github.com/pivotal/gp-stream-server/utils/db"
	"github.com/pivotal/gp-stream-server/utils/exttable"
	"github.com/pkg/errors"
)

// ServerHelper is a wrapper for various gpss server function.
// Created for easier mock. Maybe refactored later.
type ServerHelper interface {
	PrepareExtTable(s *GpssServer, request *api.OpenRequest, conn db.GPDBConnection) (string, error)
	AsyncExecInsert(table, extTable string, columns []string, postSQL string, task *LoadTask, conn db.GPDBConnection)
	AsyncExecUpdate(table, extTable string, match []string, update []string, condition string, postSQL string, task *LoadTask, conn db.GPDBConnection)
	AsyncExecMerge(dstTable, tmpTable, extTable string, match []string, update []string, insert []string, condition string, postSQL string, task *LoadTask, conn db.GPDBConnection)
	ExecPrePostSQL(sql string, conn db.GPDBConnection) error
}

// NewServerHelper creates a ServerHelper instance
func NewServerHelper() ServerHelper {
	return &ServerHelperImpl{}
}

// ServerHelperImpl implements ServerHelper, a wrapper for various gpss server function
type ServerHelperImpl struct{}

// AsyncExecInsert starts insert query in go routine
func (helper *ServerHelperImpl) AsyncExecInsert(table, extTable string, columns []string, postSQL string, task *LoadTask, conn db.GPDBConnection) {
	extparams := executor.NewExternalTableParameter(table, extTable, conn)
	ex := executor.NewInsertExecutor(extparams, columns, columns, "")

	go func() {
		var err error
		if err := task.StartQuery(); err != nil {
			gplog.Error("execInsert start err: %v", err)
			return
		}

		defer func() {
			task.EndQuery(err)
		}()

		err = conn.Begin()
		if err != nil {
			gplog.Error("execInsert Begin() err: %v", err)
			return
		}
		result, err := ex.ExecInsert()
		if task.QueryAborted() || err != nil {
			_ = conn.Rollback()
		} else {
			err = conn.Commit()
			if err != nil {
				gplog.Error("execInsert Commit() err: %v", err)
				return
			}
			affectedRows, _ := result.RowsAffected()
			task.affectedRows = affectedRows
			err = helper.ExecPrePostSQL(postSQL, conn)
		}
		gplog.Error("execInsert end err: %v", err)
	}()
}

// AsyncExecUpdate starts update query in go routine
func (helper *ServerHelperImpl) AsyncExecUpdate(table, extTable string, match []string, update []string, condition string, postSQL string, task *LoadTask, conn db.GPDBConnection) {
	extparams := executor.NewExternalTableParameter(table, extTable, conn)
	ex := executor.NewUpdateExecutor(extparams, match, update, condition)
	go func() {
		var err error
		if err := task.StartQuery(); err != nil {
			gplog.Error("execUpdate start err: %v", err)
			return
		}

		defer func() {
			task.EndQuery(err)
		}()

		err = conn.Begin()
		if err != nil {
			gplog.Error("execUpdate Begin() err: %v", err)
			return
		}
		result, err := ex.ExecUpdate()
		if task.QueryAborted() || err != nil {
			_ = conn.Rollback()
		} else {
			err = conn.Commit()
			if err != nil {
				gplog.Error("execUpdate Commit() err: %v", err)
				return
			}
			affectedRows, _ := result.RowsAffected()
			task.affectedRows = affectedRows
			err = helper.ExecPrePostSQL(postSQL, conn)
		}
		gplog.Error("execUpdate end err: %v", err)
	}()
}

// AsyncExecMerge starts merge query in go routine
func (helper *ServerHelperImpl) AsyncExecMerge(dstTable, tmpTable, extTable string, match []string, update []string, insert []string, condition string, postSQL string, task *LoadTask, conn db.GPDBConnection) {
	extparams := executor.NewExternalTableParameter(dstTable, extTable, conn)
	ex := executor.NewMergeExecutor(false, extparams, match, update, nil, insert, insert, condition, "", "")
	go func() {
		var err error
		if err := task.StartQuery(); err != nil {
			gplog.Error("execMerge start err: %v", err)
			return
		}

		defer func() {
			task.EndQuery(err)
		}()

		commit := false
		_ = conn.Begin()

		result, err := ex.ExecInsertIntoTemp(tmpTable)
		log.Printf("Insert query result %v\n", result)
		log.Println("execInsert: ", err)
		var updateAffecteRows, insertAffecteRows int64
		result, err = ex.ExecUpdateDestFromTemp(tmpTable)
		//update
		if err == nil {
			updateAffecteRows, _ = result.RowsAffected()
			//insert
			result, err = ex.ExecInsertDestFromTemp(tmpTable)
			if err == nil {
				err = ex.ExecTruncateTempTable(tmpTable)
				if err == nil && !task.QueryAborted() {
					insertAffecteRows, _ = result.RowsAffected()
					task.affectedRows = updateAffecteRows + insertAffecteRows
					commit = true
				} else {
					log.Println("truncate temp table error: ", err)
				}
			} else {
				log.Println("insert dest from temp table err: ", err)
			}
		} else {
			log.Println("update dest from temp table err: ", err)
		}

		if commit {
			_ = conn.Commit()
			err = helper.ExecPrePostSQL(postSQL, conn)
		} else {
			_ = conn.Rollback()
		}
	}()
}

// ExecPrePostSQL executes pre/post SQL
func (helper *ServerHelperImpl) ExecPrePostSQL(sql string, conn db.GPDBConnection) error {
	if sql == "" {
		return nil
	}
	_, err := conn.Exec(sql)
	return err
}

// TableContainsColumns determines if column list is in that table
func (helper *ServerHelperImpl) TableContainsColumns(schemaName string, tableName string, columns []string, conn db.GPDBConnection) error {
	types, err := conn.DescribeTable(schemaName, tableName)
	if err != nil {
		return err
	}

	for _, c := range columns {
		found := false
		for _, t := range types {
			if t.Name() == c {
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("Missing column %s", c)
		}
	}
	return nil
}

// PrepareExtTable checks if ext table exists. If not create one.
func (helper *ServerHelperImpl) PrepareExtTable(s *GpssServer, request *api.OpenRequest, conn db.GPDBConnection) (string, error) {
	ok, err := conn.CheckTableExist(request.SchemaName, request.TableName)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", errors.Errorf("Table not found: %s", db.GetQuotedSchemaTable(request.SchemaName, request.TableName))
	}

	errorLimitCount, errorLimitPercentage := getErrorLimit(request)
	extTableDesc := &exttable.GpfdistExtTableDesc{
		SourceSchema:         request.SchemaName,
		SourceTable:          request.TableName,
		DestSchema:           "",
		DestTable:            "",
		Encrypted:            s.config.GpfdistUseSSL(),
		Option:               "formatter='protobuf_in'",
		Format:               "CUSTOM",
		Address:              s.config.GpfdistAddress(),
		AppPrefix:            s.GpssPrefix,
		ErrorLimitCount:      errorLimitCount,
		ErrorLimitPercentage: errorLimitPercentage,
		RandomExtTable:       !s.config.ReuseTables(),
	}
	_ = extTableDesc.DecideDestSchemaAndTable(request.StagingSchema)

	columns := getRefColumns(request)
	if err := helper.TableContainsColumns(request.SchemaName, request.TableName, columns, conn); err != nil {
		return "", err
	}

	exttableName, err := exttable.CreateExtTable(extTableDesc, conn, false)
	return exttableName, err
}
