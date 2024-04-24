package parse

import (
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	"github.com/pivotal/gp-stream-server/utils/util"
)

// OmniGPDBTarget is corresponding to gpdb Target
type OmniGPDBTarget struct {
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
}

func (t *OmniGPDBTarget) check() (err error) {
	nu := len(t.Tables)
	if 0 == nu {
		err = util.ErrWrap(errNoMemberExists, "gpdb target tables")
		return
	}
	for _, t := range t.getTables() {
		err = t.check()
		if nil != err {
			return err
		}
	}
	return nil
}

func (t *OmniGPDBTarget) hasMultipleTables() bool {
	return len(t.Tables) > 1
}

func (t *OmniGPDBTarget) toErrorLimit() (shared.ErrorLimit, error) {
	return shared.NewErrorLimit(t.ErrorLimit)
}

func (t *OmniGPDBTarget) getFilter() string {
	return t.FilterExpression
}

func (t *OmniGPDBTarget) getTables() []*GpdbTargetTable {
	return t.Tables
}

// the final WorkSchema is composed by origin WorkSchema and first table's schema
func (t *OmniGPDBTarget) getFinalWorkSchema() (schema string) {
	schema = t.getWorkSchema()
	if "" != schema {
		return
	}
	schema = t.GetFirstSchema()
	return
}

func (t *OmniGPDBTarget) getWorkSchema() string {
	return t.WorkSchema
}

// GetFirstSchema returns the first gpdb target schema
func (t *OmniGPDBTarget) GetFirstSchema() string {
	return t.Tables[0].Schema
}

func (t *OmniGPDBTarget) getFirstTable() *GpdbTargetTable {
	return t.Tables[0]
}

// GetFirstTableName returns the first gpdb table name
func (t *OmniGPDBTarget) GetFirstTableName() string {
	return t.Tables[0].Table
}

// used to convert JobConfig
// set OmniGPDBTarget.WorkSchema by shared.ConfigMetadata.Schema
func (t *OmniGPDBTarget) setWorkSchema(s string) {
	t.WorkSchema = s
}

// used to convert JobConfig
// set OmniGPDBTarget.Filter
//
//	kafka: kafkaconfig.ConfigForeignInput.Filter
//	file: fileconfig.ConfigForeignInput.Filter
func (t *OmniGPDBTarget) setFilterExpression(s string) {
	t.FilterExpression = s
}

// used to convert JobConfig
// set OmniGPDBTarget.ErrorLimit by shared.ErrorLimit
func (t *OmniGPDBTarget) setErrorLimit(s string) {
	t.ErrorLimit = s
}

func (t *OmniGPDBTarget) setEncoding(e string) {
	t.Encoding = e
}

// GpdbTargetTable inside OmniGPDBTarget
type GpdbTargetTable struct {
	Table       string                          `yaml:"table,omitempty" mapstructure:"table"`
	Schema      string                          `yaml:"schema,omitempty" mapstructure:"schema"`
	Mode        *OmniMode                       `yaml:"mode,omitempty" mapstructure:"mode"`
	Mapping     ColumnMappings                  `yaml:"mapping,omitempty" mapstructure:"mapping"`
	Transformer *UserDefinedFunctionTransformer `yaml:"transformer,omitempty" mapstructure:"transformer"`
	Filter      string                          `yaml:"filter,omitempty" mapstructure:"filter"`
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

func (t *GpdbTargetTable) toConfigOutput() (output *shared.ConfigGreenplumOutput, err error) {
	mode := t.getRealMode()
	output = &shared.ConfigGreenplumOutput{
		Table:           t.getName(),
		Schema:          t.getSchema(),
		Mode:            mode.getName(),
		MatchColumns:    mode.getMatchColumns(),
		UpdateColumns:   mode.getUpdateColumns(),
		OrderColumns:    mode.getOrderColumns(),
		UpdateCondition: mode.getUpdateCondition(),
		DeleteCondition: mode.getDeleteCondition(),
		Mapping:         shared.ColumnMappings(t.Mapping),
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
