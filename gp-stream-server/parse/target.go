package parse

import (
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	"github.com/pivotal/gp-stream-server/utils/util"
)

// OmniTarget is corresponding to Target in yaml
type OmniTarget struct {
	Gpdb *GPDBTarget `yaml:"gpdb" mapstructure:"gpdb"`
}

func (ot *OmniTarget) check() (err error) {
	if nil == ot.Gpdb {
		err = util.ErrWrap(errNoMemberExists, "target check failed")
		return
	}
	err = ot.Gpdb.check()
	return
}

// GetGPDB returns a single gpdb target
func (ot *OmniTarget) GetGPDB() *GPDBTarget {
	return ot.Gpdb
}

// GetTable returns a single gpdb table
func (ot *OmniTarget) GetTable() string {
	return ot.GetGPDB().Tables[0].Table
}

// GPDBTarget is corresponding to gpdb Target
type GPDBTarget struct {
	Host             string             `yaml:"host,omitempty" mapstructure:"host"`
	Port             int                `yaml:"port,omitempty" mapstructure:"port"`
	User             string             `yaml:"user,omitempty" mapstructure:"user"`
	Password         string             `yaml:"password,omitempty" mapstructure:"password"`
	Database         string             `yaml:"database,omitempty" mapstructure:"database"`
	WorkSchema       string             `yaml:"work_schema,omitempty" mapstructure:"work_schema"`
	Encoding         string             `yaml:"encoding,omitempty" mapstructure:"encoding"`
	ErrorLimit       string             `yaml:"error_limit,omitempty" mapstructure:"error_limit"`
	FilterExpression string             `yaml:"filter_expression,omitempty" mapstructure:"filter_expression"`
	Tables           []*GpdbTargetTable `yaml:"tables,omitempty" mapstructure:"tables"`
	multiple         bool               // internal use
}

func (t *GPDBTarget) check() (err error) {
	nu := len(t.Tables)
	if 0 == nu {
		err = util.ErrWrap(errNoMemberExists, "gpdb target tables")
		return
	}
	if nu > 1 {
		t.multiple = true
	}
	for _, t := range t.getTables() {
		err = t.check()
		if nil != err {
			return err
		}
	}
	return nil
}

func (t *GPDBTarget) hasMultiple() bool {
	return t.multiple
}

func (t *GPDBTarget) toErrorLimit() (shared.ErrorLimit, error) {
	return shared.NewErrorLimit(t.ErrorLimit)
}

func (t *GPDBTarget) getFilter() string {
	return t.FilterExpression
}

func (t *GPDBTarget) getTables() []*GpdbTargetTable {
	return t.Tables
}

// the final WorkSchema is composed by origin WorkSchema and first table's schema
func (t *GPDBTarget) getFinalWorkSchema() (sche string) {
	sche = t.getWorkSchema()
	if "" != sche {
		return
	}
	sche = t.GetFirstSchema()
	return
}

func (t *GPDBTarget) getWorkSchema() string {
	return t.WorkSchema
}

// GetFirstSchema returns the first gpdb target schema
func (t *GPDBTarget) GetFirstSchema() string {
	return t.Tables[0].Schema
}

func (t *GPDBTarget) getFirstTable() *GpdbTargetTable {
	return t.Tables[0]
}

// GetFirstTableName returns the first gpdb table name
func (t *GPDBTarget) GetFirstTableName() string {
	return t.Tables[0].Table
}

// used to convert JobConfig
// set GPDBTarget.WorkSchema by shared.ConfigMetadata.Schema
func (t *GPDBTarget) setWorkSchema(s string) {
	t.WorkSchema = s
}

// used to convert JobConfig
// set GPDBTarget.Filter
//
//	kafka: kafkaconfig.ConfigInput.Filter
//	file: fileconfig.ConfigInput.Filter
func (t *GPDBTarget) setFilterExpression(s string) {
	t.FilterExpression = s
}

// used to convert JobConfig
// set GPDBTarget.ErrorLimit by shared.ErrorLimit
func (t *GPDBTarget) setErrorLimit(s string) {
	t.ErrorLimit = s
}

func (t *GPDBTarget) setEncoding(e string) {
	t.Encoding = e
}

// GpdbTargetTable inside GPDBTarget
type GpdbTargetTable struct {
	Table       string            `yaml:"table,omitempty" mapstructure:"table"`
	Schema      string            `yaml:"schema,omitempty" mapstructure:"schema"`
	Mode        *OmniMode         `yaml:"mode,omitempty" mapstructure:"mode"`
	Mapping     map[string]string `yaml:"mapping,omitempty" mapstructure:"mapping"`
	Transformer *GpdbTransformer  `yaml:"transformer,omitempty" mapstructure:"transformer"`
	Filter      string            `yaml:"filter,omitempty" mapstructure:"filter"`
}

func (t *GpdbTargetTable) check() (err error) {
	if nil == t.Mode {
		t.Mode = newDeafultOmniMode()
	}
	return t.Mode.check()
}

// return the real mode
func (t *GpdbTargetTable) getRealMode() moder {
	return t.Mode.getReal()
}

func (t *GpdbTargetTable) getName() string {
	return t.Table
}

func (t *GpdbTargetTable) getSchema() string {
	return t.Schema
}

func (t *GpdbTargetTable) getFilter() string {
	return t.Filter
}

func (t *GpdbTargetTable) toConfigOutput() (output *shared.ConfigOutput, err error) {
	mode := t.getRealMode()
	output = &shared.ConfigOutput{
		Table:           t.getName(),
		Schema:          t.getSchema(),
		Mode:            mode.getName(),
		MatchColumns:    mode.getMatchColumns(),
		UpdateColumns:   mode.getUpdateColumns(),
		OrderColumns:    mode.getOrderColumns(),
		UpdateCondition: mode.getUpdateCondition(),
		DeleteCondition: mode.getDeleteCondition(),
		Mapping:         shared.NewBatchColumnMap(t.Mapping),
		Filter:          t.getFilter(),
	}
	if t.Transformer != nil {
		tf := t.Transformer
		output.Transformer = &shared.ConfigUDFTransformer{
			Transform:  tf.Transform,
			Properties: tf.Properties,
			Columns:    tf.Columns,
		}
	}
	err = output.Validate()
	return
}

// GpdbTransformer inside GpdbTargetTable
type GpdbTransformer struct {
	Transform  string            `yaml:"transform,omitempty" mapstructure:"transform"`
	Properties map[string]string `yaml:"properties,omitempty" mapstructure:"properties"`
	Columns    []string          `yaml:"columns,omitempty" mapstructure:"columns"`
}
