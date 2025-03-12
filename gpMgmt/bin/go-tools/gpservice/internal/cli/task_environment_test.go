package cli_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/greenplum-db/gpdb/gpservice/constants"
	"github.com/greenplum-db/gpdb/gpservice/internal/cli"
	"github.com/greenplum-db/gpdb/gpservice/pkg/utils"
	"github.gwd.broadcom.net/TNZ/gp-common-go-libs/testhelper"
)

func TestPrintCurrentTaskEnv(t *testing.T) {
	tempDirPath := "/tmp/"
	envFile := filepath.Join(tempDirPath, constants.TaskEnvironmentConfigFileName)
	utils.GetServiceTasksEnvironmentConfigPath = func() string {
		return tempDirPath
	}
	defer func() {
		utils.GetServiceTasksEnvironmentConfigPath = utils.GetServiceTasksEnvironmentConfigPathFn
	}()

	testhelper.SetupTestLogger()

	t.Run("returns success when no error in opening file", func(t *testing.T) {
		data := []byte("A=a\nBB=bb\nCC=cc")
		err := os.WriteFile(envFile, data, 0777)
		if err != nil {
			t.Fatal(err)
		}
		defer func(name string) {
			err := os.Remove(name)
			if err != nil {
				t.Fatal(err)
			}
		}(envFile)
		err = cli.DoShowTaskEnvironment()
		if err != nil {
			t.Fatalf("expected no error, got error : %s", err.Error())
		}
	})
}
