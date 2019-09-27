package common

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/ioutil"
	"os/exec"

	"github.com/pivotal/gp-stream-server/utils/util"
)

var GpssConfig *Config

//error messages
const (
	GpssConfigErr             = "Parse gpss config file failed"
	DefaultGpssPort           = int32(5000)
	DefaultGpfdistBindAddress = "0.0.0.0"
	DefaultGpfdistPort        = int32(8080)
	DefaultReuseTable         = true
)

type SSLConfig struct {
	CertFile string
	KeyFile  string
	CAFile   string
}

type ListenConfig struct {
	Host string
	Port int32
	SSL  bool
}

type GpfdistConfig struct {
	Host        string
	Port        int32
	ReuseTables bool
	Encryption  SSLConfig
	BindAddress string
}

type Config struct {
	ListenAddress ListenConfig
	Gpfdist       GpfdistConfig
	Certificate   SSLConfig
}

func (c *Config) GrpcAddress() string {
	return fmt.Sprintf("%s:%v", c.ListenAddress.Host, c.ListenAddress.Port)
}

func (c *Config) GpfdistAddress() string {
	return fmt.Sprintf("%s:%v", c.Gpfdist.Host, c.Gpfdist.Port)
}

func (c *Config) GpfdistBindAddress() string {
	return fmt.Sprintf("%s:%v", c.Gpfdist.BindAddress, c.Gpfdist.Port)
}

func (c *Config) UseSSL() bool {
	return c.Gpfdist.Encryption.KeyFile != "" && c.Gpfdist.Encryption.CertFile != ""
}

func (c *Config) ReuseTables() bool {
	return c.Gpfdist.ReuseTables
}

func GetConfig(file string) (*Config, error) {
	c := &Config{
		ListenAddress: ListenConfig{
			Port: DefaultGpssPort,
		},
		Gpfdist: GpfdistConfig{
			BindAddress: DefaultGpfdistBindAddress,
			Port:        DefaultGpfdistPort,
			ReuseTables: DefaultReuseTable,
		},
	}
	if file != "" {
		content, err := ioutil.ReadFile(file)
		if err != nil {
			return nil, util.ErrWrap(err, GpssConfigErr)
		}
		if err := json.Unmarshal(content, c); err != nil {
			return nil, util.ErrWrap(err, GpssConfigErr)
		}

	}

	if c.Gpfdist.Host == "" {
		hostname, err := getFQDN()
		if err != nil {
			return nil, err
		}
		c.Gpfdist.Host = hostname
	}

	if c.Gpfdist.BindAddress == "" {
		c.Gpfdist.BindAddress = DefaultGpfdistBindAddress
	}
	return c, nil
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
