package utils

import (
	"fmt"
	"io"
	"path/filepath"

	"github.com/greenplum-db/gpdb/gpservice/constants"
	"github.gwd.broadcom.net/TNZ/gp-common-go-libs/gplog"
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

// TODO rename as GetConfDir and move to greenpum packages, return error and handle
func GetServiceTasksEnvironmentConfigPathFn() string {

	baseDir, err := GetBaseDir()
	if err != nil {
		gplog.Error("error getting user home directory")
		return "/nonexistent-path"
	}
	return filepath.Join(baseDir, constants.GPDBConfigDirName)
}

// copies the content of the source file to the destination file
func CopyToReadOnlyFileFn(destFilePath string, srcFilePath string) error {
	gplog.Debug("Starting to copy source file %s to read only destination file %s", srcFilePath, destFilePath)
	// Read the content of the source file
	srcContents, err := System.ReadFile(srcFilePath)
	if err != nil {
		return fmt.Errorf("unable to open source file for reading content: %s", err)
	}

	// Write the content to the destination file
	err = System.WriteFile(destFilePath, srcContents, 0644)
	if err != nil {
		return fmt.Errorf("failed to write to destination file %s: %w", destFilePath, err)
	}

	return nil
}

func ResetCopyToReadOnlyFile() {
	CopyToReadOnlyFile = CopyToReadOnlyFileFn
}
