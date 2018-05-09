// +build gpss

package main

import (
	"encoding/json"
	"fmt"
	"io/ioutil"
	"log"
	"os"

	"github.com/greenplum-db/gpss/server/controller"
	"github.com/greenplum-db/gpss/utils/gpfdist"

	_ "net/http/pprof"
)

func getConfig(file string) (*controller.Config, error) {
	c := &controller.Config{
		ListenAddress: controller.ListenConfig{
			Host: "",
			Port: 5000,
		},
		Gpfdist: controller.GpfdistConfig{
			Port: 5001,
		},
	}
	if file == "" {
		return c, nil
	}
	content, err := ioutil.ReadFile(file)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(content, c); err != nil {
		return nil, err
	}
	if !c.Validate() {
		return nil, fmt.Errorf("invalid config")
	}
	return c, nil
}

func parseConfig(conf *controller.Config) error {
	if conf.Gpfdist.Host == "" {
		hostname, err := os.Hostname()
		if err != nil {
			return err
		}
		controller.GpfdistAddress = fmt.Sprintf("%s:%d", hostname, conf.Gpfdist.Port)
	} else {
		controller.GpfdistAddress = fmt.Sprintf("%s:%d", conf.Gpfdist.Host, conf.Gpfdist.Port)
	}
	if conf.Gpfdist.Encryption.CertFile != "" && conf.Gpfdist.Encryption.KeyFile != "" {
		controller.GpfdistEncrypted = true
	}
	return nil
}

func main() {
	argc := len(os.Args)
	var conf *controller.Config
	var err error
	if argc == 1 {
		conf, err = getConfig("")
	} else {
		conf, err = getConfig(os.Args[1])
	}
	if err != nil {
		log.Fatal(err)
	}
	err = parseConfig(conf)
	if err != nil {
		log.Fatalf("parse config error: %v", err.Error())
	}

	gpfdist.StartGpfdist(conf)

	controller.Run(conf)
}
