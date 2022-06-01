package exttable

import (
	"crypto/md5"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/url"
	"strings"

	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	"github.com/pivotal/gp-stream-server/utils/db"
	"github.com/pivotal/gp-stream-server/utils/util"
	"github.com/pkg/errors"
)

const (
	MAM_EXTERNAL_TABLE_NAME_LENGTH = 63
)

var (
	errMissingSourceSchema = errors.New("Missing source schema in GpfdistExtTableDesc")
)

// ExternalTableConfig contains config information for external table.
type ExternalTableConfig struct {
	GpfdistAddress string
	GpfdistEncrypt bool
	Prefix         string
	JobKey         string
	ErrorLimit     string
	ServerID       string
	S3URL          string
	JobInfo        gpss.Job
}

// GetLocation returns the position of the external table
func (extTableConfig ExternalTableConfig) GetLocation(dstQuotedTable string) string {
	var location string
	s3url := extTableConfig.S3URL
	if s3url != "" {
		if strings.Contains(s3url, "config_server=") {
			location = fmt.Sprintf("%s%s", s3url, url.QueryEscape(dstQuotedTable))
		} else {
			location = s3url
		}
	} else {
		gpfdistPrefix := "gpfdist"
		if extTableConfig.GpfdistEncrypt {
			gpfdistPrefix = "gpfdists"
		}
		location = fmt.Sprintf("%s://%s/%s/%s", gpfdistPrefix, extTableConfig.GpfdistAddress, extTableConfig.Prefix, url.QueryEscape(dstQuotedTable))
	}
	return location
}

// GpfdistExtTableDesc contains all the fields for creating an external table
type GpfdistExtTableDesc struct {
	SourceSchema     string
	SourceTable      string
	DestSchema       string
	DestTable        string
	TableElementList string
	Format           string
	Option           string
	Config           ExternalTableConfig
}

type GpfdistExtTable struct {
	// The descriptor to create this external table
	Desc            *GpfdistExtTableDesc
	QuotedTableName string
	// true if the persistent error log feature is enabled
	PersistentLog bool
}

// ExtTableErrLog contains error log columns of external table
// each member's name should be same as column name, or use alias
type ExtTableErrLog struct {
	TimeStamp string `db:"cmdtime"`
	RawData   string
	ErrMsg    string
}

func (extTableDesc *GpfdistExtTableDesc) CalculateTableNameHash(random bool) string {
	// Determine dest table name
	hasher := md5.New()
	extTableConfig := extTableDesc.Config

	if random {
		r := make([]byte, 16)
		if _, err := rand.Read(r); err != nil {
			gpss.Glogger.Errorf("'rand.Read()' failed with error %v+", err)
		}
		// Never fails
		_, _ = hasher.Write(r)
	} else {
		// Never fails
		_, _ = hasher.Write([]byte(extTableConfig.GpfdistAddress))
		_, _ = hasher.Write([]byte(extTableDesc.SourceSchema))
		_, _ = hasher.Write([]byte(extTableDesc.SourceTable))
		_, _ = hasher.Write([]byte(extTableDesc.DestSchema))
		if extTableConfig.GpfdistEncrypt {
			_, _ = hasher.Write([]byte("encrypted"))
		}

		if extTableDesc.TableElementList != "" {
			_, _ = hasher.Write([]byte(extTableDesc.TableElementList))
		}

		_, _ = hasher.Write([]byte(extTableDesc.Format))

		if extTableDesc.Option != "" {
			_, _ = hasher.Write([]byte(extTableDesc.Option))
		}
		if extTableConfig.JobKey != "" {
			_, _ = hasher.Write([]byte(extTableConfig.JobKey))
		}
		if extTableConfig.ErrorLimit != "" {
			_, _ = hasher.Write([]byte(extTableConfig.ErrorLimit))
		}
		if extTableConfig.ServerID != "" {
			_, _ = hasher.Write([]byte(extTableConfig.ServerID))
		}
	}

	result := hasher.Sum(nil)
	return hex.EncodeToString(result)
}

// DecideDestSchemaAndTable checks the members of GpfdistExtTableDesc and fills the schema
// and table name of the external table. It will return an error when sourceSchema is missing.
func (extTableDesc *GpfdistExtTableDesc) DecideDestSchemaAndTable(stagingSchema string, random bool) (err error) {
	if extTableDesc.SourceSchema == "" {
		return errMissingSourceSchema
	}

	// Use staging schema as dest schema by default
	if stagingSchema != "" {
		extTableDesc.DestSchema = stagingSchema
	} else if extTableDesc.DestSchema == "" {
		extTableDesc.DestSchema = extTableDesc.SourceSchema
	}

	hash := extTableDesc.CalculateTableNameHash(random)

	if random && extTableDesc.Config.JobInfo != nil {
		jobName := extTableDesc.Config.JobInfo.GetInfo().Name
		extTableDesc.DestTable = extTableDesc.Config.Prefix + "ext_" + jobName
		if len(extTableDesc.DestTable) > MAM_EXTERNAL_TABLE_NAME_LENGTH {
			extTableDesc.DestTable = extTableDesc.DestTable[:MAM_EXTERNAL_TABLE_NAME_LENGTH]
		}
		return
	}

	extTableDesc.DestTable = extTableDesc.Config.Prefix + "ext_" + hash
	return
}

// CreateExtTable creates the described external table if it doesn't exist.
func CreateExtTable(extTableDesc *GpfdistExtTableDesc, conn db.GPDBConnection, reuse bool) (*GpfdistExtTable, error) {
	var err error
	extTable := GpfdistExtTable{Desc: extTableDesc}
	srcQuotedTable := db.GetQuotedSchemaTable(extTableDesc.SourceSchema, extTableDesc.SourceTable)
	dstQuotedTable := db.GetQuotedSchemaTable(extTableDesc.DestSchema, extTableDesc.DestTable)
	extTable.QuotedTableName = dstQuotedTable

	// Try to enable the persistent log only if reuse is false.
	// If reuse is true, keep the original behaviour for UX reasons.
	if reuse {
		extTable.PersistentLog = false
	} else {
		extTable.PersistentLog, err = conn.HasPersistentErrorLogSupport()
		if err != nil {
			return nil, err
		}
	}

	extTableConfig := extTableDesc.Config
	errorLimit, err := shared.NewErrorLimit(extTableConfig.ErrorLimit)
	if err != nil {
		return nil, err
	}
	errCount, errPercent, err := errorLimit.Get()
	if err != nil {
		return nil, err
	}
	if reuse {
		// Theoretically when the reuse is true, the volatile error log will always be used. This piece
		// of checking code was added at the time we decided to use persistent for both cases. it looks
		// good and I quite like it. So keep it here in case user changes the error log type manually.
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
				gpss.Glogger.Infof("Error log was not enabled for external table %s", dstQuotedTable)
				fallthrough
			default:
				extTable.PersistentLog = false
			}
			gpss.Glogger.Infof("External table %s already exist, reuse.", dstQuotedTable)
			return &extTable, nil
		}
	} else {
		//if Reuse is false, will drop the existing external table and create a new one
		err = DropExternalTable(dstQuotedTable, conn)
		if err != nil {
			return nil, err
		}
	}
	location := extTableConfig.GetLocation(dstQuotedTable)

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

	if errCount != 0 || errPercent != 0 {
		if extTable.PersistentLog {
			extTableQuery += " LOG ERRORS PERSISTENTLY "
		} else {
			extTableQuery += " LOG ERRORS "
		}
	} else {
		gpss.Glogger.Infof("Error log is not enabled for external table %s", dstQuotedTable)
	}
	if errCount != 0 {
		extTableQuery += fmt.Sprintf("SEGMENT REJECT LIMIT %v ROWS", errCount)
	} else if errPercent != 0 {
		extTableQuery += fmt.Sprintf("SEGMENT REJECT LIMIT %v PERCENT", errPercent)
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
	sql := fmt.Sprintf(`SELECT cmdtime, errmsg, COALESCE(rawdata, encode(rawbytes, 'escape')) AS rawdata FROM %s('%s')`,
		funcName, quotedExtTable)
	if startTime != "" {
		sql += fmt.Sprintf(` WHERE cmdtime >= '%v'`, startTime)
		if endTime != "" {
			sql += fmt.Sprintf(` AND cmdtime <= '%v'`, endTime)
		}
	}
	return sql
}
