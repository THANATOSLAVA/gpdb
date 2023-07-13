package s3config

import (
	"crypto/md5"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"

	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
)

var _ shared.ConfigCommonContainer = (*Config)(nil)

var (
	errMissingURL        = errors.New("Missing S3 URL")
	errMissingInputValue = errors.New("Missing Config.Input.Content")
	errWrongURL          = errors.New("URL must begin with s3://")

	errInvalidVersion  = errors.New("Only 1 and 2 are supported")
	errInvalidNewline  = errors.New("The newline could only be \r or \n or \r\n")
	errInvalidLoglevel = errors.New("Log level should be any of 'DEBUG/INFO/WARNING/ERROR' ")
	errInvalidLogtype  = errors.New("Log type should be any of 'INTERNAL/REMOTE' ")
)

const (
	s3URLPrefix = "s3://"
)

// S3Param contains all parameters that s3 needs
type S3Param struct {
	Version      string `yaml:"version,omitempty" mapstructure:"version"`
	AccessID     string `yaml:"accessid,omitempty" mapstructure:"accessid"`
	Secret       string `yaml:"secret,omitempty" mapstructure:"secret"`
	Token        string `yaml:"token,omitempty" mapstructure:"token"`
	ChunkSize    int64  `yaml:"chunksize,omitempty" mapstructure:"chunksize"`
	ThreadNum    int64  `yaml:"threadnum,omitempty" mapstructure:"threadnum"`
	NewLine      string `yaml:"gpcheckcloud_newline,omitempty" mapstructure:"gpcheckcloud_newline"`
	AutoCompress *bool  `yaml:"autocompress,omitempty" mapstructure:"autocompress"`

	LogLevel      string `yaml:"loglevel,omitempty" mapstructure:"loglevel"`
	LogType       string `yaml:"logtype,omitempty" mapstructure:"logtype"`
	LogServerHost string `yaml:"logserverhost,omitempty" mapstructure:"logserverhost"`
	LogServerPort int32  `yaml:"logserverport,omitempty" mapstructure:"logserverport"`

	Encryption           *bool  `yaml:"encryption,omitempty" mapstructure:"encryption"`
	DebugCurl            *bool  `yaml:"debug_curl,omitempty" mapstructure:"debug_curl"`
	Proxy                string `yaml:"proxy,omitempty" mapstructure:"proxy"`
	VerifyCert           *bool  `yaml:"verifycert,omitempty" mapstructure:"verifycert"`
	ServerSideEncryption string `yaml:"server_side_encryption,omitempty" mapstructure:"server_side_encryption"`
	LowSpeedLimit        int64  `yaml:"low_speed_limit,omitempty" mapstructure:"low_speed_limit"`
	LowSpeedTime         int64  `yaml:"low_speed_time,omitempty" mapstructure:"low_speed_time"`
	section              string // For internal use
}

// Check() validate the parameter of S3Param and set section of the config section
func (S3 *S3Param) Check(section string) error {
	if nil == S3 {
		return nil
	}
	if len(S3.Version) != 0 {
		if S3.Version != "1" && S3.Version != "2" {
			return errInvalidVersion
		}
	}
	if len(S3.NewLine) != 0 {
		if S3.NewLine != "\r" && S3.NewLine != "\r\n" && S3.NewLine != "\n" {
			return errInvalidNewline
		}
	}
	loglevel := S3.LogLevel
	if len(loglevel) != 0 {
		if !(strings.EqualFold(loglevel, "DEBUG") || strings.EqualFold(loglevel, "WARNING") ||
			strings.EqualFold(loglevel, "ERROR") || strings.EqualFold(loglevel, "INFO")) {
			return errInvalidLoglevel
		}
	}
	if len(S3.LogType) != 0 {
		if !(strings.EqualFold(S3.LogType, "INTERNAL") || strings.EqualFold(S3.LogType, "REMOTE")) {
			return errInvalidLogtype
		}
	}
	S3.section = section
	return nil
}

// Format2Ini transform the S3Param into ini file string
func (S3 *S3Param) Format2Ini() string {
	if nil == S3 {
		return ""
	}
	inistr := fmt.Sprintf("[%s]\n", S3.section)
	if len(S3.Version) != 0 {
		inistr += fmt.Sprintf("version = %s\n", S3.Version)
	}
	if len(S3.AccessID) != 0 {
		inistr += fmt.Sprintf("accessid = %s\n", S3.AccessID)
	}
	if len(S3.Secret) != 0 {
		inistr += fmt.Sprintf("secret = %s\n", S3.Secret)
	}
	if len(S3.Token) != 0 {
		inistr += fmt.Sprintf("token = %s\n", S3.Token)
	}
	if S3.ChunkSize != 0 {
		inistr += fmt.Sprintf("chunksize = %d\n", S3.ChunkSize)
	}
	if S3.ThreadNum != 0 {
		inistr += fmt.Sprintf("threadnum = %d\n", S3.ThreadNum)
	}
	if len(S3.NewLine) != 0 {
		var eol string
		switch S3.NewLine {
		case "\r":
			eol = "\\r"
		case "\n":
			eol = "\\n"
		case "\r\n":
			eol = "\\r\\n"
		}
		inistr += fmt.Sprintf("gpcheckcloud_newline = %s\n", "\""+eol+"\"")
	}
	if S3.AutoCompress != nil {
		inistr += fmt.Sprintf("autocompress = %t\n", *S3.AutoCompress)
	}

	if len(S3.LogLevel) != 0 {
		inistr += fmt.Sprintf("loglevel = %s\n", S3.LogLevel)
	}
	if len(S3.LogType) != 0 {
		inistr += fmt.Sprintf("logtype = %s\n", S3.LogType)
	}
	if len(S3.LogServerHost) != 0 {
		inistr += fmt.Sprintf("logserverhost = %s\n", S3.LogServerHost)
	}
	if S3.LogServerPort != 0 {
		inistr += fmt.Sprintf("logserverport = %d\n", S3.LogServerPort)
	}

	if S3.Encryption != nil {
		inistr += fmt.Sprintf("encryption = %t\n", *S3.Encryption)
	}
	if S3.DebugCurl != nil {
		inistr += fmt.Sprintf("debug_curl = %t\n", *S3.DebugCurl)
	}
	if len(S3.Proxy) != 0 {
		inistr += fmt.Sprintf("proxy = %s\n", S3.Proxy)
	}
	if S3.VerifyCert != nil {
		inistr += fmt.Sprintf("verifycert = %t\n", *S3.VerifyCert)
	}
	if len(S3.ServerSideEncryption) != 0 {
		inistr += fmt.Sprintf("server_side_encryption = %s\n", S3.ServerSideEncryption)
	}
	if S3.LowSpeedLimit != 0 {
		inistr += fmt.Sprintf("low_speed_limit = %d\n", S3.LowSpeedLimit)
	}
	if S3.LowSpeedTime != 0 {
		inistr += fmt.Sprintf("low_speed_time = %d\n", S3.LowSpeedTime)
	}

	return inistr
}

// ConfigS3Source contains source url prefixed with s3:// and S3Params
type ConfigS3Source struct {
	URL     string   `yaml:"URL"`
	S3Param *S3Param `yaml:"s3param, omitempty"`
}

type ConfigS3Task struct {
	PrepareStatement  string `yaml:"prepare_statement, omitempty"`
	TeardownStatement string `yaml:"teardown_statement, omitempty"`
}

// GetPrepareStatement returns prepare task sql statement
func (c *Config) GetPrepareStatement() string {
	return c.Task.PrepareStatement
}

// GetTeardownStatement returns teardown task sql statement
func (c *Config) GetTeardownStatement() string {
	return c.Task.TeardownStatement
}

// GetS3Path returns the real s3 path
func (cfs *ConfigS3Source) GetS3Path() string {
	return cfs.URL
}

// GetForeignInput gets ConfigInput, part of ConfigContainer
func (c *Config) GetForeignInput() *shared.ConfigForeignInput {
	return &shared.ConfigForeignInput{
		Filter:     c.Input.Filter,
		Encoding:   c.Input.Encoding,
		ErrorLimit: c.Input.ErrorLimit,
	}
}

// GetGreenplumOutput gets ConfigGreenplumOutput, part of ConfigContainer
func (c *Config) GetGreenplumOutput() *shared.ConfigGreenplumOutput {
	return &c.Output
}

// GetGreenplumOutputs returns ConfigGreenplumOutput for s3 config
func (c *Config) GetGreenplumOutputs() []*shared.ConfigGreenplumOutput {
	outputs := []*shared.ConfigGreenplumOutput{&c.Output}
	return outputs
}

func (c *Config) GetGreenplumInputs() []*shared.ConfigGreenplumInput {
	panic("unsupported by foreign source s3 job")
}

// GetMetadata gets ConfigMetadata, part of ConfigContainer
func (c *Config) GetMetadata() *shared.ConfigMetadata {
	return &c.Metadata
}

// GetSchedule gets ConfigSchedule, part of ConfigContainer
func (c *Config) GetSchedule() *shared.ConfigSchedule {
	return &c.Schedule
}

// GetAlert gets ConfigAlert, part of ConfigContainer
func (c *Config) GetAlert() *shared.ConfigAlert {
	return &c.Alert
}

// ConfigInput is config input s3
type ConfigInput struct {
	Content    shared.SourceDataFormatter
	Filter     string
	Encoding   string
	ErrorLimit shared.ErrorLimit
}

// Config is the internal struct for job config
type Config struct {
	DBConnection shared.GreenplumConnection
	Source       ConfigS3Source
	Input        ConfigInput
	Output       shared.ConfigGreenplumOutput
	Metadata     shared.ConfigMetadata
	Schedule     shared.ConfigSchedule
	Alert        shared.ConfigAlert
	Task         ConfigS3Task
}

// GetConfigKey gets unique job key
func (c *Config) GetConfigKey() string {
	hasher := md5.New()
	_, _ = hasher.Write([]byte(c.DBConnection.Database))
	_, _ = hasher.Write([]byte(c.Metadata.Schema))
	_, _ = hasher.Write([]byte(c.Output.Table))
	_, _ = hasher.Write([]byte(c.Source.URL))
	result := hasher.Sum(nil)
	return hex.EncodeToString(result)
}

// GetConfigKeyByID returns unique config key by output ID
func (c *Config) GetConfigKeyByID(id int) string {
	outputs := c.GetGreenplumOutputs()
	if id < 0 || id >= len(outputs) {
		return ""
	}
	output := outputs[id]
	hasher := md5.New()
	_, _ = hasher.Write([]byte(c.DBConnection.Database))
	_, _ = hasher.Write([]byte(c.Metadata.Schema))
	_, _ = hasher.Write([]byte(output.Table))
	_, _ = hasher.Write([]byte(c.Source.URL))
	result := hasher.Sum(nil)
	return hex.EncodeToString(result)
}

// Standardize converts elements in the config to the standard config items. e.g.: Make string enums to lower cases.
func (c *Config) Standardize() {
	c.Output.Mode = strings.ToLower(c.Output.Mode)
}

// Validate checks for incorrect config values
func (c *Config) Validate() error {
	if c.Source.URL == "" {
		// Shouldn't happen, catch by validateNode
		return errMissingURL
	}

	if !strings.HasPrefix(c.Source.URL, s3URLPrefix) {
		return errWrongURL
	}

	port := c.DBConnection.Port
	if port <= 0 || port >= 65536 {
		return errors.New("Invalid config parameter 'Port'")
	}
	if c.Input.Content == nil {
		return errMissingInputValue
	}

	err := c.Output.Validate()
	if err != nil {
		return err
	}
	return nil
}
