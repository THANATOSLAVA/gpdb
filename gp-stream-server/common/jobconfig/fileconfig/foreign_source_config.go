package fileconfig

import (
	"crypto/md5"
	"encoding/hex"
	"errors"
	"os/exec"
	"strings"

	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
)

var _ shared.ConfigCommonContainer = (*ForeignSourceJobConfig)(nil)

var (
	errMissingInputValue = errors.New("Missing FILE.INPUT.VALUE")
	errCSVNotSupported   = errors.New("CSV is not supported with META")
	errWrongExec         = errors.New("Exec command not exist")
	errMultiSource       = errors.New("File url and EXEC can only exist one")
	errNoSource          = errors.New("Source must include one of URL or EXEC")
)

// ForeignSourceJobConfig is the internal struct for job config
type ForeignSourceJobConfig struct {
	DBConnection shared.GreenplumConnection
	Source       ConfigFileSource
	Input        ConfigInput
	Output       shared.ConfigGreenplumOutput
	Metadata     shared.ConfigMetadata
	Task         ConfigTask
	Schedule     shared.ConfigSchedule
	Alert        shared.ConfigAlert
}

// ConfigFileSource contains source url prefixed with file://
type ConfigFileSource struct {
	URL  string     `yaml:"URL" default:"NULL"`
	EXEC ConfigExec `yaml:"EXEC, omitempty"`
}

type ConfigExec struct {
	Command      string `yaml:"COMMAND" default:"NULL"`
	Workdir      string `yaml:"WORKDIR" default:"NULL"`
	StderrAsFail bool   `yaml:"STDERR_AS_FAIL" default:"false"`
}

// ConfigInput is config input file
type ConfigInput struct {
	Content    shared.SourceDataFormatter
	Meta       shared.SourceDataFormatter
	Filter     string
	Encoding   string
	ErrorLimit shared.ErrorLimit
}

func NewConfigFileSource(url string, exec ConfigExec) ConfigFileSource {
	return ConfigFileSource{URL: url, EXEC: exec}
}

// GetFilePath returns the real file path by remove prefix
func (cfs *ConfigFileSource) GetFilePath() string {
	if cfs.URL != "" {
		return cfs.URL[len(fileURLPrefix):]
	}
	return ""
}

func (cfs *ConfigFileSource) GetCmd() (string, string) {
	if cfs.EXEC.Command != "" {
		return cfs.EXEC.Command, cfs.EXEC.Workdir
	}
	return "", ""
}

// GetForeignInput gets ConfigInput, part of ConfigContainer
func (c *ForeignSourceJobConfig) GetForeignInput() *shared.ConfigForeignInput {
	return &shared.ConfigForeignInput{
		Filter:     c.Input.Filter,
		Encoding:   c.Input.Encoding,
		ErrorLimit: c.Input.ErrorLimit,
	}
}

// GetErrLimit returns  error limit string
func (c *ForeignSourceJobConfig) GetErrLimit() string {
	return c.Input.ErrorLimit.String()
}

// GetFilter returns filter string
func (c *ForeignSourceJobConfig) GetFilter() string {
	return c.Input.Filter
}

// GetEncoding returns encoding string
func (c *ForeignSourceJobConfig) GetEncoding() string {
	return c.Input.Encoding
}

// GetGreenplumOutput gets ConfigGreenplumOutput, part of ConfigContainer
func (c *ForeignSourceJobConfig) GetGreenplumOutput() *shared.ConfigGreenplumOutput {
	return &c.Output
}

// GetGreenplumOutputs returns ConfigGreenplumOutput for file config
func (c *ForeignSourceJobConfig) GetGreenplumOutputs() []*shared.ConfigGreenplumOutput {
	return []*shared.ConfigGreenplumOutput{&c.Output}
}

func (c *ForeignSourceJobConfig) GetGreenplumInputs() []*shared.ConfigGreenplumInput {
	panic("unsupported by foreign source file job")
}

// GetOutputFilter returns ForeignSourceJobConfig Output Filter for file config
func (c *ForeignSourceJobConfig) GetOutputFilter() string {
	return c.Output.Filter
}

// GetMetadata gets ConfigMetadata, part of ConfigContainer
func (c *ForeignSourceJobConfig) GetMetadata() *shared.ConfigMetadata {
	return &c.Metadata
}

// GetMetaSchema  returns work schema
func (c *ForeignSourceJobConfig) GetMetaSchema() string {
	return c.Metadata.Schema
}

// GetSchedule gets ConfigSchedule, part of ConfigContainer
func (c *ForeignSourceJobConfig) GetSchedule() *shared.ConfigSchedule {
	return &c.Schedule
}

// GetAlert gets ConfigAlert, part of ConfigContainer
func (c *ForeignSourceJobConfig) GetAlert() *shared.ConfigAlert {
	return &c.Alert
}

// GetConfigKey gets unique job key
func (c *ForeignSourceJobConfig) GetConfigKey() string {
	hasher := md5.New()
	_, _ = hasher.Write([]byte(c.DBConnection.Database))
	_, _ = hasher.Write([]byte(c.Metadata.Schema))
	_, _ = hasher.Write([]byte(c.Output.Table))
	if c.Source.URL != "" {
		_, _ = hasher.Write([]byte(c.Source.URL))
	} else {
		_, _ = hasher.Write([]byte(c.Source.EXEC.Command))
	}

	result := hasher.Sum(nil)
	return hex.EncodeToString(result)
}

// GetConfigKeyByID returns unique config key by output ID
func (c *ForeignSourceJobConfig) GetConfigKeyByID(id int) string {
	outputs := c.GetGreenplumOutputs()
	if id < 0 || id >= len(outputs) {
		return ""
	}
	output := outputs[id]
	hasher := md5.New()
	_, _ = hasher.Write([]byte(c.DBConnection.Database))
	_, _ = hasher.Write([]byte(c.Metadata.Schema))
	_, _ = hasher.Write([]byte(output.Table))
	if c.Source.URL != "" {
		_, _ = hasher.Write([]byte(c.Source.URL))
	} else {
		_, _ = hasher.Write([]byte(c.Source.EXEC.Command))
	}

	result := hasher.Sum(nil)
	return hex.EncodeToString(result)
}

// Standardize converts elements in the config to the standard config items. e.g.: Make string enums to lower cases.
func (c *ForeignSourceJobConfig) Standardize() {
	output := c.GetGreenplumOutput()
	output.Mode = strings.ToLower(output.Mode)
	if output.Transformer != nil {
		output.Transformer.Transform = strings.TrimSpace(strings.ToLower(output.Transformer.Transform))
	}
	outputs := c.GetGreenplumOutputs()
	for _, output := range outputs {
		// cast transform udf to lower case and trim
		if output.Transformer != nil {
			output.Transformer.Transform = strings.TrimSpace(strings.ToLower(output.Transformer.Transform))
		}
	}
}

// Validate checks for incorrect config values
func (c *ForeignSourceJobConfig) Validate() error {

	if c.Source.URL != "" && c.Source.EXEC.Command != "" {
		return errMultiSource
	}
	if c.Source.URL == "" && c.Source.EXEC.Command == "" {
		return errNoSource
	}

	if c.Source.URL != "" && !strings.HasPrefix(c.Source.URL, fileURLPrefix) {
		return errWrongURL
	}

	if c.Source.EXEC.Command != "" {
		cmd := strings.Split(c.Source.EXEC.Command, " ")[0]
		if _, err := exec.LookPath(cmd); err != nil {
			return errWrongExec
		}
	}

	port := c.DBConnection.Port
	if port <= 0 || port >= 65536 {
		return errors.New("Invalid config parameter 'Port'")
	}

	err := c.Output.Validate()
	if err != nil {
		return err
	}
	return nil
}

// GetPrepareStatement returns prepare SQL statement before job start
func (c *ForeignSourceJobConfig) GetPrepareStatement() string {
	return c.Task.PrepareSQL
}

// GetTeardownStatement returns teardown SQL statement after job finished
func (c *ForeignSourceJobConfig) GetTeardownStatement() string {
	return c.Task.TeardownSQL
}

// ParseForeignSourceJobConfigOfV2 parse byte string and construct job config
func ParseForeignSourceJobConfigOfV2(data []byte) (*ForeignSourceJobConfig, error) {
	v2, err := ParseFileConfigV2(data)
	if err != nil {
		return nil, err
	}
	cfg, err := buildForeignSourceJobConfigFromV2(v2)
	if err != nil {
		return nil, err
	}
	err = cfg.Schedule.Validate()
	if err != nil {
		return nil, err
	}
	err = cfg.Alert.Validate()
	if err != nil {
		return nil, err
	}
	cfg.Standardize()
	err = cfg.Validate()
	if err != nil {
		return nil, err
	}
	return cfg, nil
}
