package program

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/greenplum-db/gpdb/gpservice/constants"
	"github.com/greenplum-db/gpdb/gpservice/pkg/gpservice_config"
	"github.com/greenplum-db/gpdb/gpservice/pkg/utils"
	"github.com/spf13/cobra"
	"github.gwd.broadcom.net/TNZ/gp-common-go-libs/gplog"
)

type LockDir struct {
	DirPath string
}

func NewLockDir(cmd *cobra.Command) (*LockDir, error) {
	errPrefix := fmt.Sprintf("creating lock directory for %s", cmd.CommandPath())

	conf, err := gpservice_config.Read()
	if err != nil {
		return nil, fmt.Errorf("%s: %w", errPrefix, err)
	}

	lockDir := &LockDir{
		DirPath: filepath.Join(conf.GetGPDBUtilsDir(), strings.ReplaceAll(cmd.CommandPath(), " ", "_")),
	}

	if lockDir.IsProcessRunning() {
		return nil, fmt.Errorf("lockfile %s/pid indicates that an instance of %s is already running with PID %d. If this is not the case, remove the lockfile directory at %s",
			lockDir.DirPath, cmd.CommandPath(), os.Getpid(), lockDir.DirPath)
	}

	if err := lockDir.Create(); err != nil {
		return nil, fmt.Errorf("%s: %w", errPrefix, err)
	}
	return lockDir, nil
}

func (ld *LockDir) IsProcessRunning() bool {
	pidFilePath := filepath.Join(ld.DirPath, constants.LockDirPidFileName)

	raw, err := utils.System.ReadFile(pidFilePath)
	if err != nil {
		gplog.Debug("Readfile failed err: %v", err)
		return false
	}

	pid, err := strconv.Atoi(string(raw))
	if err != nil {
		gplog.Debug("strconv failed err: %v", err)
		return false
	}

	//If pid is found then verify if the process is actually running
	if utils.CheckPid(pid) {
		return true
	}

	return false
}

func (ld *LockDir) Create() error {
	err := os.MkdirAll(ld.DirPath, 0700)
	if err != nil {
		return err
	}

	pidFilePath := filepath.Join(ld.DirPath, constants.LockDirPidFileName)
	file, err := utils.System.Create(pidFilePath)
	if err != nil {
		return err
	}
	defer file.Close()

	_, err = file.WriteString(fmt.Sprint(os.Getpid()))
	if err != nil {
		return err
	}

	return nil
}

func (ld *LockDir) Remove() error {
	return utils.System.RemoveAll(ld.DirPath)
}
