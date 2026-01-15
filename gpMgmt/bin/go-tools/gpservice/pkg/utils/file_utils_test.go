package utils_test

import (
	"errors"
	"os"
	"testing"

	"github.com/greenplum-db/gpdb/gpservice/pkg/task_utils"

	"github.com/greenplum-db/gpdb/gpservice/pkg/utils"

	"github.gwd.broadcom.net/TNZ/gp-common-go-libs/testhelper"
)

func TestReadYamlFile(t *testing.T) {
	testhelper.SetupTestLogger()

	t.Run("Should be successful for valid parameters", func(t *testing.T) {
		fileContent := `
- name: task1
  pre_hook: echo "Running task1 PreHook"
  cmd: sleep 10
  post_hook: echo "Running task1 posthook"
  schedule: '* * * * *'
`
		fd, err := os.CreateTemp("/tmp", "unit-test-sample-cfg-*.yaml")
		if err != nil {
			t.Fatalf("error creating test temp file:%v", err)
		}
		_, err = fd.Write([]byte(fileContent))
		if err != nil {
			t.Fatalf("error writing to test temp file:%v", err)
		}
		defer func() { _ = os.Remove(fd.Name()) }()

		err = utils.ReadYamlFile(&[]task_utils.Task{}, fd.Name())
		if err != nil {
			t.Fatalf("Expected no error got error %s", err)
		}
	})

	t.Run("errors out for an invalid file path", func(t *testing.T) {
		expectedErr := errors.New("file read failed")
		utils.System.Open = func(name string) (*os.File, error) {
			return nil, expectedErr
		}
		defer utils.ResetSystemFunctions()

		err := utils.ReadYamlFile(&task_utils.Task{}, "/some/invalid/path")
		if !errors.Is(err, expectedErr) {
			t.Fatalf("got %#v, want %#v", err, expectedErr)
		}
	})

	t.Run("error out for any non relevant parameters", func(t *testing.T) {
		fileContent := `
extrNewParameter : "bad paramter"
- name : "task name"
	cmd : echo "some command"
`
		fd, err := os.CreateTemp("/tmp", "unit-test-sample-cfg-*.yaml")
		if err != nil {
			t.Fatalf("error creating test temp file:%v", err)
		}
		_, err = fd.Write([]byte(fileContent))
		if err != nil {
			t.Fatalf("error writing to test temp file:%v", err)
		}
		defer func() { _ = os.Remove(fd.Name()) }()

		err = utils.ReadYamlFile(&task_utils.Task{}, fd.Name())
		if err == nil {
			t.Fatalf("Expected error but no error")
		}
	})
}
