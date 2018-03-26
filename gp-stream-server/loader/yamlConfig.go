package main

import (
	"io/ioutil"
	"log"
	"os"

	yaml "gopkg.in/yaml.v2"
)

type Config struct {
	Database string
	User     string
	Host     string
	Port     int
	GpssHost string
	GpssPort int
	Gpload   struct {
		Input struct {
			Source struct {
				File []string
			}
			Columns    map[string]string
			Format     string
			Delimiter  string
			ErrorLimit int
		}
		Output struct {
			Table     string
			Mode      string
			BlockSize int
		}
	}
}

var config Config

func getString(k interface{}, v interface{}) string {
	value, ok := v.(string)
	if ok {
		return value
	}
	log.Fatalf("Invalid config value %v for %v\n", v, k)
	os.Exit(1)
	return ""
}
func getInt(k interface{}, v interface{}) int {
	value, ok := v.(int)
	if ok {
		return value
	}
	log.Fatalf("Invalid config value %v for %v\n", v, k)
	return 0
}

func getGpload(v interface{}) {
	m, ok := v.(map[interface{}]interface{})
	if !ok {
		log.Fatalf("Invalid config value for gpload: %v\n", v)
	}
	for key, value := range m {
		switch key {
		case "INPUT":
			getInput(value)
		case "OUTPUT":
			getOutput(value)
		}
	}
}

func getSource(v interface{}) {
	m, ok := v.(map[interface{}]interface{})
	if !ok {
		log.Fatalf("Invalid config value for gpload.input.source: %v\n", v)
	}
	f, ok := m["FILE"]
	if !ok {
		log.Fatalf("FILE not found for gpload.input.source\n")
	}
	if f == nil {
		log.Fatal("Source file is empty")
	}
	arr := f.([]interface{})
	for _, file := range arr {
		str := getString("FILE", file)
		files := append(config.Gpload.Input.Source.File, str)
		config.Gpload.Input.Source.File = files
	}
}

func getColumns(v interface{}) {
	arr, ok := v.([]interface{})
	if !ok {
		log.Fatalf("Invalid config value for gpload.input.columns: %v\n", v)
	}
	config.Gpload.Input.Columns = make(map[string]string)
	for _, a := range arr {
		m, ok := a.(map[interface{}]interface{})
		if !ok {
			log.Fatalf("Invalid config value for gpload.input.columns: %v\n", a)
		}
		for key, value := range m {
			colKey := getString(key, key)
			colVal := getString(colKey, value)
			config.Gpload.Input.Columns[colKey] = colVal
		}
	}
}

func getInput(v interface{}) {
	values, ok := v.([]interface{})
	if !ok {
		log.Fatalf("Invalid config value for gpload.input: %v\n", v)
	}
	for _, maps := range values {
		m, ok := maps.(map[interface{}]interface{})
		if ok {
			for key, value := range m {
				switch key {
				case "FORMAT":
					config.Gpload.Input.Format = getString(key, value)
				case "DELIMITER":
					config.Gpload.Input.Delimiter = getString(key, value)
				case "ERROR_LIMIT":
					config.Gpload.Input.ErrorLimit = getInt(key, value)
				case "SOURCE":
					getSource(value)
				case "COLUMNS":
					getColumns(value)
				}
			}
		}
	}
}
func getOutput(v interface{}) {
	values, ok := v.([]interface{})
	if !ok {
		log.Fatalf("Invalid config value for gpload.output: %v\n", v)
	}
	for _, maps := range values {
		m, _ := maps.(map[interface{}]interface{})
		for key, value := range m {
			switch key {
			case "TABLE":
				config.Gpload.Output.Table = getString(key, value)
			case "MODE":
				config.Gpload.Output.Mode = getString(key, value)
			}
		}
	}
}
func readConfig(configFile string) {
	data, err := ioutil.ReadFile(configFile)
	if err != nil {
		log.Fatalf("error: %v", err)
	}

	m := make(map[string]interface{})
	err = yaml.Unmarshal([]byte(data), &m)
	if err != nil {
		log.Fatalf("error: %v", err)
	}
	for key, value := range m {
		switch key {
		case "DATABASE":
			config.Database = getString(key, value)
		case "USER":
			config.User = getString(key, value)
		case "HOST":
			config.Host = getString(key, value)
		case "PORT":
			config.Port = getInt(key, value)
		case "GPSSHOST":
			config.GpssHost = getString(key, value)
		case "GPSSPORT":
			config.GpssPort = getInt(key, value)
		case "GPLOAD":
			getGpload(value)
		}
	}
}
