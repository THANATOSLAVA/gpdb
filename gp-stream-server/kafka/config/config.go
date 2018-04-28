package config

import (
	"fmt"
	"io/ioutil"

	yaml "gopkg.in/yaml.v2"
)

type Column struct {
	Name string
}

type Config struct {
	Database string `yaml:"DATABASE"`
	User     string `yaml:"USER"`
	Host     string `yaml:"HOST"`
	Port     int    `yaml:"PORT"`
	Kafka    struct {
		Input struct {
			Source struct {
				Brokers string `yaml:"Brokers"`
				Topic   string
			} `yaml:"SOURCE"`
			Columns    []Column `yaml:"COLUMNS"`
			Format     string   `yaml:"FORMAT"`
			ErrorLimit int      `yaml:"ERROR_LIMIT"`
		} `yaml:"INPUT"`
		Output struct {
			Table string `yaml:"TABLE"`
		} `yaml:"OUTPUT"`
	} `yaml:"KAFKA"`
}

func ParseConfig(configFile string) (*Config, error) {
	data, err := ioutil.ReadFile(configFile)
	if err != nil {
		fmt.Println(err)
		return nil, err
	}
	config := Config{}
	err = yaml.Unmarshal([]byte(data), &config)
	if err != nil {
		fmt.Printf("Paser config file %s error %v\n", configFile, err)
	}
	return &config, nil
}
