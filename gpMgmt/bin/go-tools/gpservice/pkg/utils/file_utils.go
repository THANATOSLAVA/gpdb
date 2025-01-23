package utils

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/greenplum-db/gpdb/gpservice/constants"
	"github.com/spf13/viper"
	"gopkg.in/yaml.v3"
)

var (
	CopyToReadOnlyFile                   = CopyToReadOnlyFileFn
	GetServiceTasksEnvironmentConfigPath = GetServiceTasksEnvironmentConfigPathFn
)

// Reads yaml file and unmarshal contents
// into the struct object
func ReadYamlFile[T any](contents *T, filePath string) error {
	yfile, err := System.Open(filePath)
	if err != nil {
		return err
	}

	// error is thrown if non-relevant fields are present in the configuration file
	decoder := yaml.NewDecoder(yfile)
	decoder.KnownFields(true)

	// Decode the file contents into the provided struct
	err = decoder.Decode(contents)
	if err != nil {
		if err == io.EOF {
			return nil // Reached the end of the file successfully
		}
		return fmt.Errorf("error decoding YAML configuration file: %w", err)
	}

	return nil
}

func GetServiceTaskConfigPath() string {
	return filepath.Join(viper.GetString("gphome"), constants.TaskConfigFileName)
}

func GetServiceTasksEnvironmentConfigPathFn() string {
	userHome, err := os.UserHomeDir()
	if err != nil {
		panic("error getting user home directory")
	}
	return filepath.Join(userHome, "greenplum-7", "config")
}

// copies the content of the source file to the destination file
func CopyToReadOnlyFileFn(destFilePath string, srcFilePath string) error {
	// Read the content of the source file
	srcContents, err := System.ReadFile(srcFilePath)
	if err != nil {
		return fmt.Errorf("unable to open source file for reading content: %s", err)
	}

	// Write the content to the destination file
	err = System.WriteFile(destFilePath, srcContents, 0644)
	if err != nil {
		return err
	}

	return nil
}

func ResetCopyToReadOnlyFile() {
	CopyToReadOnlyFile = CopyToReadOnlyFileFn
}
