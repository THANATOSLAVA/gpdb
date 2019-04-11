package common

import (
	"encoding/json"
	"fmt"
	"io/ioutil"
	"os"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
)

var GpssConfig *Config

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

func (c *Config) UseSSL() bool {
	return c.Gpfdist.Encryption.KeyFile != "" && c.Gpfdist.Encryption.CertFile != ""
}

func (c *Config) ReuseTables() bool {
	return c.Gpfdist.ReuseTables
}

func GetConfig(file string) *Config {
	host, _ := os.Hostname()
	c := &Config{
		ListenAddress: ListenConfig{
			Port: 5000,
		},
		Gpfdist: GpfdistConfig{
			Host:        host,
			Port:        8080,
			ReuseTables: true,
		},
	}
	if file == "" {
		return c
	}
	content, err := ioutil.ReadFile(file)
	if err != nil {
		gplog.Fatal(err, "Failed to read config file")
	}
	if err := json.Unmarshal(content, c); err != nil {
		gplog.Fatal(err, "Failed to parse config file")
	}

	if c.Gpfdist.Host == "" {
		c.Gpfdist.Host = host
	}

	return c
}
