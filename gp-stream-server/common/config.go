package common

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/ioutil"
	"os/exec"
	"strings"

	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/utils/util"
)

//error messages
const (
	GpssConfigErr             = "Parse gpss config file failed"
	DefaultGpssPort           = int32(5000)
	DefaultGpfdistBindAddress = "0.0.0.0"
	DefaultGpfdistPort        = int32(8080)
	DefaultReuseTable         = true
)

var (
	// for shadow password in json
	manyStars = strings.Repeat("*", 10)
)

// errors
var (
	ErrMonitorConfigInvalid = errors.New("monitor config is invalid, monitor.prometheus.listening can't be empty")
)

//SSLConfig includes certificate and key for gpss or gpfdist
type SSLConfig struct {
	CertFile string
	KeyFile  string
	CAFile   string
}

//ListenConfig includes gpss server listening address and encryption config
type ListenConfig struct {
	Host        string
	Port        int32
	DebugPort   int32
	Certificate SSLConfig
}

//GpfdistConfig includes gpfdist server listening address and encryption config
type GpfdistConfig struct {
	Host        string
	Port        int32
	ReuseTables bool
	Certificate SSLConfig
	BindAddress string
}

// JobFileStoreConfig represents the job file store config.
type JobFileStoreConfig struct {
	Directory string `json:"directory,omitempty"`
}

// JobStoreConfig represents the job store config.
type JobStoreConfig struct {
	File *JobFileStoreConfig `json:"file,omitempty"`
}

// GetConfig get config from file content and fill it with default values
func GetConfig(file string) (c *Config, err error) {
	c = NewDefaultConfig()
	if file != "" {
		content, err := ioutil.ReadFile(file)
		if err != nil {
			return nil, util.ErrWrap(err, GpssConfigErr)
		}
		if err := json.Unmarshal(content, c); err != nil {
			return nil, util.ErrWrap(err, GpssConfigErr)
		}
	}
	err = c.FillConfigOptions()
	if nil != err {
		return
	}
	err = c.verify()
	return c, err
}

// NewConfig returns a config.
func NewConfig() *Config {
	return &Config{}
}

//Config is the structure of gpss config
type Config struct {
	ListenAddress ListenConfig
	Gpfdist       GpfdistConfig
	Shadow        *Shadow         `json:"shadow,omitempty"`
	Logging       *LoggingConfig  `json:"logging,omitempty"`
	Monitor       *Monitor        `json:"monitor,omitempty"`
	JobStore      *JobStoreConfig `json:"jobstore,omitempty"`
}

func (c *Config) verify() (err error) {
	err = verifyMonitor(c.Monitor)
	if nil != err {
		return
	}
	err = verifyLogging(c.Logging)
	return
}

// GrpcAddress returns the GPSS's listen host and port
func (c *Config) GrpcAddress() string {
	return fmt.Sprintf("%s:%v", c.ListenAddress.Host, c.ListenAddress.Port)
}

// GpfdistAddress returns gpfdist's listen address
func (c *Config) GpfdistAddress() string {
	return fmt.Sprintf("%s:%v", c.Gpfdist.Host, c.Gpfdist.Port)
}

// GpfdistBindAddress returns gpfist's bindAddress
func (c *Config) GpfdistBindAddress() string {
	return fmt.Sprintf("%s:%v", c.Gpfdist.BindAddress, c.Gpfdist.Port)
}

// GpfdistUseSSL returns whether gpfidst uses SSL
func (c *Config) GpfdistUseSSL() bool {
	return c.Gpfdist.Certificate.KeyFile != "" && c.Gpfdist.Certificate.CertFile != ""
}

// GpssUseSSL returns whether gpss uses SSL
func (c *Config) GpssUseSSL() bool {
	return c.ListenAddress.Certificate.KeyFile != "" && c.ListenAddress.Certificate.CertFile != ""
}

// ReuseTables returns all tables which are reused
func (c *Config) ReuseTables() bool {
	return c.Gpfdist.ReuseTables
}

// GetShadowKey returns the key in shadow field
func (c *Config) GetShadowKey() string {
	shadow := c.Shadow
	if nil == shadow {
		return ""
	}
	return shadow.GetKey()
}

// GetBackendLogLevel returns log level of backend
func (c *Config) GetBackendLogLevel() string {
	if c.Logging == nil {
		return ""
	}
	return c.Logging.BackendLevel
}

// GetFrontendLogLevel returns log level of frontend
func (c *Config) GetFrontendLogLevel() string {
	if c.Logging == nil {
		return ""
	}
	return c.Logging.FrontendLevel
}

// SetLoggingDir set log dir
func (c *Config) SetLoggingDir(dir string) {
	if c.Logging == nil {
		c.Logging = &LoggingConfig{dir: dir}
		return
	}
	c.Logging.dir = dir
}

// GetLoggingDir returns log dir
func (c *Config) GetLoggingDir() string {
	if c.Logging == nil {
		return ""
	}
	return c.Logging.dir
}

// GetJobStoreConfig returns the job store config.
func (c *Config) GetJobFileStoreConfig() *JobFileStoreConfig {
	if c.JobStore != nil {
		return c.JobStore.File
	}
	return nil
}

// GetDebugPort returns debug port
func (c *Config) GetDebugPort() int32 {
	return c.ListenAddress.DebugPort
}

// NewDefaultConfig return a default Config
// this func initializes the options such as ReuseTables(bool) that
// can't be recognized if it is set by user or not(maybe empty),
// so it can't be combined with func FillConfigOptions
// the config flow is:
// 1. conf := NewDefaultConfig()
// 2. set conf fields by yourself
// 3. call conf.FillConfigOptions() to ensure valid option
func NewDefaultConfig() *Config {
	c := &Config{
		ListenAddress: ListenConfig{
			Port: DefaultGpssPort,
		},
		Gpfdist: GpfdistConfig{
			Port:        DefaultGpfdistPort,
			ReuseTables: DefaultReuseTable,
		},
		Logging: &LoggingConfig{},
	}
	return c
}

// FillConfigOptions fill config with default values
// since the config options may be replace with empty string from file content
// this function is here to ensure options(gpfdist host, bind address) are valid
func (c *Config) FillConfigOptions() (err error) {
	if "" == c.Gpfdist.Host {
		hostname, err := getFQDN()
		if err != nil {
			return err
		}
		c.Gpfdist.Host = hostname
	}
	if "" == c.Gpfdist.BindAddress {
		c.Gpfdist.BindAddress = DefaultGpfdistBindAddress
	}
	return nil
}

//golang os.Hostname() can not get long host name
func getFQDN() (string, error) {
	cmd := exec.Command("/bin/hostname", "-f")
	var out bytes.Buffer
	cmd.Stdout = &out
	err := cmd.Run()
	if err != nil {
		return "", util.ErrWrap(err, "/bin/hostname -f to get long hostname failed.")
	}
	outPutString := out.String()
	if outPutString == "" {
		return "", errors.New("/bin/hostname -f got an empty hostname")
	}
	fqdn := outPutString[:len(outPutString)-1] //remove EOL
	return fqdn, nil
}

// Shadow has the key for encryption.
type Shadow struct {
	Key *ShadowKey
}

// ShadowKey is the key in Shadow.
type ShadowKey string

// GetKey returns the key value
func (s *Shadow) GetKey() string {
	if nil != s.Key {
		return string(*s.Key)
	}
	return ""
}

// MarshalJSON hides the key field
func (sk *ShadowKey) MarshalJSON() ([]byte, error) {
	type shadowKey ShadowKey
	var star = shadowKey(manyStars)
	return json.Marshal(&star)
}

// LoggingConfig is the config for log.
type LoggingConfig struct {
	BackendLevel  string `json:"backendlevel,omitempty"`
	FrontendLevel string `json:"frontendlevel,omitempty"`
	dir           string // internal use
}

// verify log level
func verifyLogging(lc *LoggingConfig) error {
	var ok, ok1 bool = true, true
	if "" != lc.BackendLevel {
		lc.BackendLevel, ok = gpss.CheckLogLevel(lc.BackendLevel)
	}
	if "" != lc.FrontendLevel {
		lc.FrontendLevel, ok1 = gpss.CheckLogLevel(lc.FrontendLevel)
	}
	if !ok || !ok1 {
		return gpss.ErrInvalidLogLevel
	}
	return nil
}

func verifyMonitor(m *Monitor) error {
	switch {
	case nil == m:
	case nil == m.Prom:
	case "" == m.Prom.Listening:
		return ErrMonitorConfigInvalid
	}
	return nil
}

// Monitor contains prometheus param
type Monitor struct {
	Prom *Prom `json:"prometheus,omitempty"`
}

// Prom represents prometheus config
type Prom struct {
	Listening string `json:"listening,omitempty"`
}

// GetPromAddress return the prom address.
func (c *Config) GetPromAddress() string {
	if nil == c.Monitor {
		return ""
	}
	if nil == c.Monitor.Prom {
		return ""
	}
	return c.Monitor.Prom.Listening
}
