package exttable

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"github.com/pivotal/gp-stream-server/services"
	"net/url"
	"strings"

	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	"github.com/pivotal/gp-stream-server/utils/db"
	"github.com/pivotal/gp-stream-server/utils/util"
)

const (
	MaxExternalTableNameLength = 63
	protocolGpfdist            = "gpfdist"
	protocolGpfdists           = "gpfdists"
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
	Encoding       string
}

// GetLocation returns the position of the external table
func (extTableConfig ExternalTableConfig) GetLocation(dstQuotedTable string) string {
	if s3url := extTableConfig.S3URL; s3url != "" {
		if strings.Contains(s3url, "config_server=") {
			return fmt.Sprintf("%s%s", s3url, url.QueryEscape(dstQuotedTable))
		} else {
			return s3url
		}
	} else {
		var protocol string
		if extTableConfig.GpfdistEncrypt {
			protocol = protocolGpfdists
		} else {
			protocol = protocolGpfdist
		}
		return fmt.Sprintf("%s://%s/%s/%s", protocol, extTableConfig.GpfdistAddress, extTableConfig.Prefix, url.QueryEscape(dstQuotedTable))
	}
}

// GpfdistExtTableDesc contains all the fields for creating an external table
type GpfdistExtTableDesc struct {
	writable     bool
	SourceSchema string
	SourceTable  string
	DestSchema   string
	DestTable    string
	columns      []shared.Column
	Format       string
	Option       string
	Config       ExternalTableConfig
}

func (desc *GpfdistExtTableDesc) GetWritable() bool {
	return desc.writable
}

func (desc *GpfdistExtTableDesc) SetWritable(writable bool) *GpfdistExtTableDesc {
	desc.writable = writable
	return desc
}

func (desc *GpfdistExtTableDesc) GetSourceSchema() string {
	return desc.SourceSchema
}

func (desc *GpfdistExtTableDesc) SetSourceSchema(sourceSchema string) *GpfdistExtTableDesc {
	desc.SourceSchema = sourceSchema
	return desc
}

func (desc *GpfdistExtTableDesc) GetSourceTable() string {
	return desc.SourceTable
}

func (desc *GpfdistExtTableDesc) SetSourceTable(sourceTable string) *GpfdistExtTableDesc {
	desc.SourceTable = sourceTable
	return desc
}

func (desc *GpfdistExtTableDesc) GetDestSchema() string {
	return desc.DestSchema
}

func (desc *GpfdistExtTableDesc) SetDestSchema(destSchema string) *GpfdistExtTableDesc {
	desc.DestSchema = destSchema
	return desc
}

func (desc *GpfdistExtTableDesc) GetDestTable() string {
	return desc.DestTable
}

func (desc *GpfdistExtTableDesc) SetDestTable(destTable string) *GpfdistExtTableDesc {
	desc.DestTable = destTable
	return desc
}

func (desc *GpfdistExtTableDesc) GetColumns() []shared.Column {
	return desc.columns
}

func (desc *GpfdistExtTableDesc) SetColumns(columns []shared.Column) *GpfdistExtTableDesc {
	desc.columns = columns
	return desc
}

func (desc *GpfdistExtTableDesc) GetFormat() string {
	return desc.Format
}

func (desc *GpfdistExtTableDesc) SetFormat(format string) *GpfdistExtTableDesc {
	desc.Format = format
	return desc
}

func (desc *GpfdistExtTableDesc) GetOption() string {
	return desc.Option
}

func (desc *GpfdistExtTableDesc) SetOption(option string) *GpfdistExtTableDesc {
	desc.Option = option
	return desc
}

func (desc *GpfdistExtTableDesc) GetConfig() ExternalTableConfig {
	return desc.Config
}

func (desc *GpfdistExtTableDesc) SetConfig(config ExternalTableConfig) *GpfdistExtTableDesc {
	desc.Config = config
	return desc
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

func (desc *GpfdistExtTableDesc) CalculateTableNameHash() string {
	// Determine dest table name
	hasher := md5.New()
	extTableConfig := desc.Config

	// Never fails
	if desc.writable {
		_, _ = hasher.Write([]byte("writable"))
	}
	_, _ = hasher.Write([]byte(extTableConfig.GpfdistAddress))
	_, _ = hasher.Write([]byte(desc.SourceSchema))
	_, _ = hasher.Write([]byte(desc.SourceTable))
	_, _ = hasher.Write([]byte(desc.DestSchema))
	if extTableConfig.GpfdistEncrypt {
		_, _ = hasher.Write([]byte("encrypted"))
	}

	if l := shared.FormatColumnsToString(desc.columns); l != "" {
		_, _ = hasher.Write([]byte(l))
	}

	_, _ = hasher.Write([]byte(desc.Format))

	if desc.Option != "" {
		_, _ = hasher.Write([]byte(desc.Option))
	}
	if extTableConfig.JobKey != "" {
		_, _ = hasher.Write([]byte(extTableConfig.JobKey))
	}
	if extTableConfig.Encoding != "" {
		_, _ = hasher.Write([]byte(extTableConfig.Encoding))
	}
	if extTableConfig.ErrorLimit != "" {
		_, _ = hasher.Write([]byte(extTableConfig.ErrorLimit))
	}
	if extTableConfig.ServerID != "" {
		_, _ = hasher.Write([]byte(extTableConfig.ServerID))
	}

	result := hasher.Sum(nil)
	return hex.EncodeToString(result)
}

// DecideDestSchemaAndTable checks the members of GpfdistExtTableDesc and fills the schema
// and table name of the external table. It will return an error when sourceSchema is missing.
func (desc *GpfdistExtTableDesc) DecideDestSchemaAndTable(stagingSchema string, random bool) (err error) {
	// Use staging schema as dest schema by default
	if stagingSchema != "" {
		desc.DestSchema = stagingSchema
	} else if desc.DestSchema == "" {
		desc.DestSchema = desc.SourceSchema
	}

	if random && desc.Config.JobInfo != nil {
		jobName := desc.Config.JobInfo.GetInfo().Name
		desc.DestTable = desc.Config.Prefix + "ext_" + jobName
		if len(desc.DestTable) > MaxExternalTableNameLength {
			desc.DestTable = desc.DestTable[:MaxExternalTableNameLength]
		}
		return
	}

	hash := desc.CalculateTableNameHash()
	desc.DestTable = desc.Config.Prefix + "ext_" + hash
	return
}

// CreateExtTable creates the described external table if it doesn't exist.
func CreateExtTable(ctx context.Context, desc *GpfdistExtTableDesc, conn db.GPDBConnection, reuse bool) (*GpfdistExtTable, error) {
	var err error
	externalTable := GpfdistExtTable{Desc: desc}
	dstQuotedTable := db.GetQuotedSchemaTable(desc.DestSchema, desc.DestTable)
	dstTableExpression := db.NewTableExpression(desc.DestSchema, desc.DestTable)
	externalTable.QuotedTableName = dstQuotedTable

	// Try to enable the persistent log only if reuse is false.
	// If reuse is true, keep the original behaviour for UX reasons.
	if reuse {
		externalTable.PersistentLog = false
	} else {
		if externalTable.PersistentLog, err = conn.HasPersistentErrorLogSupport(); err != nil {
			return nil, err
		}
	}

	extTableConfig := desc.Config
	if reuse {
		// Theoretically when the reuse is true, the volatile error log will always be used. This piece
		// of checking code was added at the time we decided to use persistent for both cases. it looks
		// good and I quite like it. So keep it here in case user changes the error log type manually.
		var info *db.ExtTableInfo
		if info, err = conn.GetExtTableInfo(desc.DestSchema, desc.DestTable); err != nil {
			err = util.ErrWrapf(err, "failed to check existence of table: %s", dstQuotedTable)
			return nil, err
		}
		if info != nil {
			switch info.LogErrors {
			case db.ErrorLogPersistent:
				externalTable.PersistentLog = true
			case db.ErrorLogDisable:
				services.ContextEffectiveLogger(ctx).Infof("Error log was not enabled for external table %s", dstQuotedTable)
				fallthrough
			default:
				externalTable.PersistentLog = false
			}
			services.ContextEffectiveLogger(ctx).Infof("External table %s already exist, reuse.", dstQuotedTable)
			return &externalTable, nil
		}
	} else {
		//if Reuse is false, will drop the existing external table and create a new one
		if _, err = conn.ExecSQLQuery(db.NewDropTableQuery(dstTableExpression, true)); err != nil {
			err = util.ErrWrapf(err, "failed to drop external table: %s", dstQuotedTable)
			return nil, err
		}
	}

	q := db.NewCreateExternalTableQuery()
	q.SetWritable(desc.GetWritable())
	q.SetTable(dstTableExpression)
	if columnCount := len(desc.columns); columnCount == 0 || shared.IgnoredColumnCount(desc.columns) == columnCount {
		// there's no columns or all columns are ignored, so we use "like" here
		q.SetLike(db.NewTableExpression(desc.SourceSchema, desc.SourceTable))
	} else {
		q.SetColumns(desc.columns)
	}
	q.SetLocation(extTableConfig.GetLocation(dstQuotedTable))
	q.SetFormat(desc.Format)
	q.SetOption(desc.Option)
	q.SetEncoding(extTableConfig.Encoding)
	q.SetPersistentLog(externalTable.PersistentLog)

	// set error count and error limit
	errorLimit, err := shared.NewErrorLimit(extTableConfig.ErrorLimit)
	if err != nil {
		return nil, err
	}
	if errCount, errPercent, err := errorLimit.Get(); err != nil {
		return nil, err
	} else {
		q.SetErrCount(errCount)
		q.SetErrPercent(errPercent)
	}

	if _, err = conn.ExecSQLQuery(q); err != nil {
		err = util.ErrWrapf(err, "failed to create external table: %s, sql: %s", dstQuotedTable, q.Construct())
		return nil, err
	}
	return &externalTable, nil
}

func NewGpfdistExtTableDesc() *GpfdistExtTableDesc {
	return &GpfdistExtTableDesc{}
}
