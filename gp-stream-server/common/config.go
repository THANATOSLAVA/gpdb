package common

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/ioutil"
	"os/exec"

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

func GetConfig(file string) *Config {
	c := &Config{
		ListenAddress: ListenConfig{
			Port: 5000,
		},
		Gpfdist: GpfdistConfig{
			BindAddress: "0.0.0.0",
			Port:        8080,
			ReuseTables: true,
		},
	}
	if file != "" {
		content, err := ioutil.ReadFile(file)
		if err != nil {
			gplog.Fatal(err, "Failed to read config file")
		}
		if err := json.Unmarshal(content, c); err != nil {
			gplog.Fatal(err, "Failed to parse config file")
		}
	}

	if c.Gpfdist.Host == "" {
		c.Gpfdist.Host = GetFQDN()
	}

	if c.Gpfdist.BindAddress == "" {
		c.Gpfdist.BindAddress = "0.0.0.0"
	}
	return c
}

//golong os.Hostname() can not get long host name
func GetFQDN() string {
	cmd := exec.Command("/bin/hostname", "-f")
	var out bytes.Buffer
	cmd.Stdout = &out
	err := cmd.Run()
	if err != nil {
		gplog.Fatal(err, "/bin/hostname to get long host name failed.")
	}
	outPutString := out.String()
	fqdn := outPutString[:len(outPutString)-1] //remove EOL
	return fqdn
}
