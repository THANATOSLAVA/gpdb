package fileconfig

import (
	"crypto/md5"
	"encoding/hex"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
)

var _ shared.ConfigCommonContainer = (*ForeignTargetJobConfig)(nil)

// ConfigFileTarget contains target url prefixed with file://
type ConfigFileTarget struct {
	URL string `yaml:"URL" default:"NULL"`
}

// ConfigOutput is config input file
type ConfigOutput struct {
	Target  ConfigFileTarget
	Content shared.TargetDataFormatter
}

// ForeignTargetJobConfig is the internal struct for job config
type ForeignTargetJobConfig struct {
	DBConnection shared.GreenplumConnection
	Inputs       []*shared.ConfigGreenplumInput
	Outputs      []ConfigOutput
	Metadata     shared.ConfigMetadata
	Commit       shared.ConfigCommit
	Schedule     shared.ConfigSchedule
	Alert        shared.ConfigAlert
}

func (config *ForeignTargetJobConfig) GetForeignInput() *shared.ConfigForeignInput {
	panic("unsupported by foreign target file job")
}

func (config *ForeignTargetJobConfig) GetGreenplumOutput() *shared.ConfigGreenplumOutput {
	panic("unsupported by foreign target file job")
}

func (config *ForeignTargetJobConfig) GetGreenplumOutputs() []*shared.ConfigGreenplumOutput {
	panic("unsupported by foreign target file job")
}

func (config *ForeignTargetJobConfig) GetGreenplumInputs() []*shared.ConfigGreenplumInput {
	return config.Inputs
}

func (config *ForeignTargetJobConfig) GetMetadata() *shared.ConfigMetadata {
	return &config.Metadata
}

func (config *ForeignTargetJobConfig) GetSchedule() *shared.ConfigSchedule {
	return &config.Schedule
}

func (config *ForeignTargetJobConfig) GetAlert() *shared.ConfigAlert {
	return &config.Alert
}

func (config *ForeignTargetJobConfig) GetConfigKeyByID(id int) string {
	panic("unsupported by foreign target file job")
}

func (config *ForeignTargetJobConfig) Validate() error {
	return nil
}

func (config *ForeignTargetJobConfig) Standardize() {

}

// GetConfigKey gets unique job key
func (config *ForeignTargetJobConfig) GetConfigKey() string {
	digester := md5.New()
	_, _ = digester.Write([]byte(config.DBConnection.Database))
	_, _ = digester.Write([]byte(config.Metadata.Schema))
	for _, input := range config.Inputs {
		if input.Table != "" {
			_, _ = digester.Write([]byte(input.Table))
		}
		if input.Query != "" {
			_, _ = digester.Write([]byte(input.Query))
		}
	}
	for _, output := range config.Outputs {
		_, _ = digester.Write([]byte(output.Target.URL))
	}
	result := digester.Sum(nil)
	return hex.EncodeToString(result)
}
