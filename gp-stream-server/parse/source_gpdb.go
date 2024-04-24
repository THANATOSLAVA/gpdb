package parse

import (
	"errors"

	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	"github.com/pivotal/gp-stream-server/utils/util"
)

// OmniGPDBSource is corresponding to GPDBSource in proto
type OmniGPDBSource struct {
	Host       string             `yaml:"host,omitempty" mapstructure:"host"`
	Port       int                `yaml:"port,omitempty" mapstructure:"port"`
	User       string             `yaml:"user,omitempty" mapstructure:"user"`
	Password   string             `yaml:"password,omitempty" mapstructure:"password"`
	Database   string             `yaml:"database,omitempty" mapstructure:"database"`
	WorkSchema string             `yaml:"work_schema,omitempty" mapstructure:"work_schema"`
	Encoding   string             `yaml:"encoding,omitempty" mapstructure:"encoding"`
	Tables     []*GpdbSourceTable `yaml:"tables,omitempty" mapstructure:"tables"`
	Queries    []string           `yaml:"queries,omitempty" mapstructure:"queries"`
	Task       *OmniGpdbTask      `yaml:"task,omitempty" mapstructure:"task"`
}

func (source *OmniGPDBSource) GetTables() []*GpdbSourceTable {
	return source.Tables
}

func (source *OmniGPDBSource) GetQueries() []string {
	return source.Queries
}

func (source *OmniGPDBSource) getWorkSchema() string {
	return source.WorkSchema
}

// GetFirstSchema returns the first gpdb source schema
func (source *OmniGPDBSource) GetFirstSchema() string {
	return source.Tables[0].Schema
}

// GetFinalWorkSchema returns the final WorkSchema is composed by origin WorkSchema and first table's schema
func (source *OmniGPDBSource) GetFinalWorkSchema() (schema string) {
	schema = source.getWorkSchema()
	if "" != schema {
		return
	}
	schema = source.GetFirstSchema()
	return
}

func (source *OmniGPDBSource) Check() (err error) {
	if len(source.Tables) == 0 && len(source.Queries) == 0 {
		err = util.ErrWrap(errNoMemberExists, "gpdb source tables and queries")
		return
	}
	for _, t := range source.GetTables() {
		err = t.Check()
		if nil != err {
			return err
		}
	}
	return nil
}

func (source *OmniGPDBSource) getBatchSize() *OmniBatchSize {
	if nil != source.Task {
		return source.Task.BatchSize
	}
	return nil
}

func (source *OmniGPDBSource) getBatchSizeFields() (maxCount, intervalMs int) {
	bs := source.getBatchSize()
	if nil == bs {
		return 0, 0
	}
	return bs.MaxCount, bs.IntervalMs
}

func (source *OmniGPDBSource) toConfigCommit() (shared.ConfigCommit, error) {
	maxCount, intervalMs := source.getBatchSizeFields()
	commit := shared.ConfigCommit{MaxRow: int64(maxCount), Interval: int64(intervalMs)}
	return commit, nil
}

// GpdbSourceTable inside OmniGPDBSource
type GpdbSourceTable struct {
	Table       string                          `yaml:"table,omitempty" mapstructure:"table"`
	Schema      string                          `yaml:"schema,omitempty" mapstructure:"schema"`
	Mapping     ColumnMappings                  `yaml:"mapping,omitempty" mapstructure:"mapping"`
	Transformer *UserDefinedFunctionTransformer `yaml:"transformer,omitempty" mapstructure:"transformer"`
	Filter      string                          `yaml:"filter,omitempty" mapstructure:"filter"`
}

func (t *GpdbSourceTable) Check() (err error) {
	if t.Table == "" {
		return errors.New("missing table name in gpdb source table")
	}
	return nil
}

func (t *GpdbSourceTable) GetTableName() string {
	return t.Table
}

func (t *GpdbSourceTable) GetSchema() string {
	return t.Schema
}

func (t *GpdbSourceTable) GetFilter() string {
	return t.Filter
}

func (t *GpdbSourceTable) toConfigInput() (input *shared.ConfigGreenplumInput, err error) {
	input = &shared.ConfigGreenplumInput{
		Table:   t.GetTableName(),
		Schema:  t.GetSchema(),
		Mapping: shared.ColumnMappings(t.Mapping),
		Filter:  t.GetFilter(),
	}
	if t.Transformer != nil {
		tf := t.Transformer
		input.Transformer = &shared.ConfigUDFTransformer{
			Transform:  tf.Transform,
			Properties: tf.Properties,
			Columns:    tf.Columns,
		}
	}
	err = input.Validate()
	return
}

// OmniGpdbTask is corresponding to Task in proto
type OmniGpdbTask struct {
	BatchSize *OmniBatchSize `yaml:"batch_size,omitempty" mapstructure:"batch_size"`
}
