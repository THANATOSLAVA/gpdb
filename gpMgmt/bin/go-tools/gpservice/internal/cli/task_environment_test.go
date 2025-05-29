package cli_test

import (
	"os"
	"testing"

	"github.com/greenplum-db/gpdb/gpservice/pkg/task_utils"
	"github.com/greenplum-db/gpdb/gpservice/testutils"

	"github.com/greenplum-db/gpdb/gpservice/internal/cli"
	"github.gwd.broadcom.net/TNZ/gp-common-go-libs/testhelper"
)

func TestPrintCurrentTaskEnv(t *testing.T) {
	_, cleanup := testutils.SetupMockGPDBBaseDir(t)
	defer cleanup()

	envFile, err := task_utils.GetServiceTaskEnvFile()
	if err != nil {
		t.Fatalf("could not get service task env file: %s", err.Error())
	}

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
