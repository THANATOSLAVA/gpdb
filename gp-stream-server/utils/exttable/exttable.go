package exttable

import (
	"crypto/md5"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"net/url"

	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/utils/db"
	"github.com/pivotal/gp-stream-server/utils/util"
	"github.com/pkg/errors"
)

var (
	errMissingSourceSchema = errors.New("Missing source schema in GpfdistExtTableDesc")
)

// GpfdistExtTableDesc contains all the fields for creating an external table
type GpfdistExtTableDesc struct {
	SourceSchema         string
	SourceTable          string
	DestSchema           string
	DestTable            string
	TableElementList     string
	Encrypted            bool
	Address              string
	AppPrefix            string
	Format               string
	Option               string
	ErrorLimitCount      int64
	ErrorLimitPercentage int32
	RandomExtTable       bool
	JobKey               string
}

type GpfdistExtTable struct {
	// The descriptor to create this external table
	Desc            *GpfdistExtTableDesc
	QuotedTableName string
	// true if the persistent error log feature is enabled
	PersistentLog bool
}

// Each member's name should be same as column name, or use alias
type ExtTableErrLog struct {
	TimeStamp string `db:"cmdtime"`
	RawData   string
	ErrMsg    string
}

func (extTableDesc *GpfdistExtTableDesc) CalculateTableNameHash() string {
	// Determin dest table name
	hasher := md5.New()

	if extTableDesc.RandomExtTable {
		r := make([]byte, 16)
		if _, err := rand.Read(r); err != nil {
			gpss.Glogger.Errorf("'rand.Read()' failed with error %v+", err)
		}
		// Never fails
		_, _ = hasher.Write(r)
	} else {
		// Never fails
		_, _ = hasher.Write([]byte(extTableDesc.Address))
		_, _ = hasher.Write([]byte(extTableDesc.SourceSchema))
		_, _ = hasher.Write([]byte(extTableDesc.SourceTable))
		_, _ = hasher.Write([]byte(extTableDesc.DestSchema))
		if extTableDesc.Encrypted {
			_, _ = hasher.Write([]byte("encrypted"))
		}

		if extTableDesc.TableElementList != "" {
			_, _ = hasher.Write([]byte(extTableDesc.TableElementList))
		}

		_, _ = hasher.Write([]byte(extTableDesc.Format))

		if extTableDesc.Option != "" {
			_, _ = hasher.Write([]byte(extTableDesc.Option))
		}
		if extTableDesc.JobKey != "" {
			_, _ = hasher.Write([]byte(extTableDesc.JobKey))
		}

		if extTableDesc.ErrorLimitCount != 0 {
			_ = binary.Write(hasher, binary.BigEndian, uint64(extTableDesc.ErrorLimitCount))
		} else if extTableDesc.ErrorLimitPercentage != 0 {
			_ = binary.Write(hasher, binary.BigEndian, uint32(extTableDesc.ErrorLimitPercentage))
		}
	}

	result := hasher.Sum(nil)
	return hex.EncodeToString(result)
}

// DecideDestSchemaAndTable checks the members of GpfdistExtTableDesc and fills the schema
// and table name of the external table. It will return an error when sourceSchema is missing.
func (extTableDesc *GpfdistExtTableDesc) DecideDestSchemaAndTable(stagingSchema string) (err error) {
	if extTableDesc.SourceSchema == "" {
		return errMissingSourceSchema
	}

	// Use staging schema as dest schema by default
	if stagingSchema != "" {
		extTableDesc.DestSchema = stagingSchema
	} else if extTableDesc.DestSchema == "" {
		extTableDesc.DestSchema = extTableDesc.SourceSchema
	}

	hash := extTableDesc.CalculateTableNameHash()
	extTableDesc.DestTable = extTableDesc.AppPrefix + "ext_" + hash
	return
}

// CreateExtTable creates the described external table if it doesn't exist.
func CreateExtTable(extTableDesc *GpfdistExtTableDesc, conn db.GPDBConnection, noReuse bool) (*GpfdistExtTable, error) {
	var err error
	extTable := GpfdistExtTable{Desc: extTableDesc}
	srcQuotedTable := db.GetQuotedSchemaTable(extTableDesc.SourceSchema, extTableDesc.SourceTable)
	dstQuotedTable := db.GetQuotedSchemaTable(extTableDesc.DestSchema, extTableDesc.DestTable)
	extTable.QuotedTableName = dstQuotedTable
	extTable.PersistentLog, err = conn.HasPersistentErrorLogSupport()
	if err != nil {
		return nil, err
	}

	//if noReuse is configured, will drop the existing external table and create a new one
	if noReuse {
		err = DropExternalTable(dstQuotedTable, conn)
		if err != nil {
			return nil, err
		}
	} else {
		var info *db.ExtTableInfo
		info, err = conn.GetExtTableInfo(extTableDesc.DestSchema, extTableDesc.DestTable)
		if err != nil {
			err = util.ErrWrapf(err, "failed to check existence of table: %s", dstQuotedTable)
			return nil, err
		}
		if info != nil {
			switch info.LogErrors {
			case db.ErrorLogPersistent:
				extTable.PersistentLog = true
			case db.ErrorLogDisable:
				gpss.Glogger.Warnf("Error log was not enabled for external table %s", dstQuotedTable)
				fallthrough
			default:
				extTable.PersistentLog = false
			}
			gpss.Glogger.Infof("External table %s already exist, reuse.", dstQuotedTable)
			return &extTable, nil
		}
	}

	gpfdistPrefix := "gpfdist"
	if extTableDesc.Encrypted {
		gpfdistPrefix = "gpfdists"
	}

	location := fmt.Sprintf("%s://%s/%s/%s", gpfdistPrefix, extTableDesc.Address, extTableDesc.AppPrefix, url.QueryEscape(dstQuotedTable))

	tableElementList := ""
	if extTableDesc.TableElementList != "" {
		tableElementList = extTableDesc.TableElementList
	} else {
		tableElementList = "LIKE " + srcQuotedTable
	}
	extTableQuery := fmt.Sprintf(`CREATE EXTERNAL TABLE %s(%s) LOCATION('%s') FORMAT '%s'`, dstQuotedTable, tableElementList, location, extTableDesc.Format)

	if extTableDesc.Option != "" {
		extTableQuery += fmt.Sprintf(`(%s) `, extTableDesc.Option)
	}

	if extTableDesc.ErrorLimitCount != 0 || extTableDesc.ErrorLimitPercentage != 0 {
		if extTable.PersistentLog {
			extTableQuery += " LOG ERRORS PERSISTENTLY "
		} else {
			extTableQuery += " LOG ERRORS "
		}
	}
	if extTableDesc.ErrorLimitCount != 0 {
		extTableQuery += fmt.Sprintf("SEGMENT REJECT LIMIT %v ROWS", extTableDesc.ErrorLimitCount)
	} else if extTableDesc.ErrorLimitPercentage != 0 {
		extTableQuery += fmt.Sprintf("SEGMENT REJECT LIMIT %v PERCENT", extTableDesc.ErrorLimitPercentage)
	}
	_, err = conn.Exec(extTableQuery)
	err = util.ErrWrapf(err, "failed to create external table: %s, sql: %s", dstQuotedTable, extTableQuery)
	if err != nil {
		return nil, err
	}
	return &extTable, nil
}

// DropExternalTable drops an external table
func DropExternalTable(quotedExtTable string, conn db.GPDBConnection) (err error) {
	extTableQuery := fmt.Sprintf(`DROP EXTERNAL TABLE IF EXISTS %s`, quotedExtTable)
	_, err = conn.Exec(extTableQuery)
	err = util.ErrWrapf(err, "failed to drop external table: %s", quotedExtTable)
	return
}

// GetErrorLogSQL returns SQL srting which can get error log between startTime and endTime
// for quotedExtTable
func GetErrorLogSQL(quotedExtTable, startTime, endTime string, persistentLog bool) string {
	funcName := ""
	if persistentLog {
		funcName = "gp_read_persistent_error_log"
	} else {
		funcName = "gp_read_error_log"
	}
	sql := fmt.Sprintf(`SELECT cmdtime, errmsg, COALESCE(rawdata, encode(rawbytes, 'escape')) AS rawdata
		FROM %s('%s')`, funcName, quotedExtTable)
	if startTime != "" {
		sql += fmt.Sprintf(` WHERE cmdtime >= '%v'`, startTime)
		if endTime != "" {
			sql += fmt.Sprintf(` AND cmdtime <= '%v'`, endTime)
		}
	}
	return sql
}
