package testutils

import (
	"fmt"
	"os"
	"strconv"
)

func CreateTmpTaskFile(prefix string, fileModeStr ...string) (*os.File, error) {
	// Create a temporary file
	file, err := os.CreateTemp("/tmp", prefix)
	if err != nil {
		return nil, err
	}

	defer func() {
		if closeErr := file.Close(); closeErr != nil && err == nil {
			err = closeErr
		} else {
			err = fmt.Errorf("error: %v, close error: %v", err, closeErr)
		}
	}()

	// Make the temporary file executable if a mode is provided
	if len(fileModeStr) > 0 {
		mode, err := strconv.ParseUint(fileModeStr[0], 8, 32)
		if err != nil {
			return nil, err
		}
		if err := os.Chmod(file.Name(), os.FileMode(mode)); err != nil {
			return nil, err
		}
	}

	return file, nil
}

func DeleteTmpTaskFile(configFd *os.File) error {
	err := os.Remove(configFd.Name())
	if err != nil {
		return fmt.Errorf("could not remove config file: %w", err)
	}
	return nil
}

func OverWriteTaskConfigFileContent(fd *os.File, content []byte) error {
	// Reopen the file with write-only and truncate mode to overwrite it
	file, err := os.OpenFile(fd.Name(), os.O_WRONLY|os.O_TRUNC, 0666)
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := file.Close(); closeErr != nil && err == nil {
			err = closeErr
		} else {
			err = fmt.Errorf("error: %v, close error: %v", err, closeErr)
		}
	}()

	// Write new content to the file
	if _, err = file.Write(content); err != nil {
		return err
	}

	return nil
}
