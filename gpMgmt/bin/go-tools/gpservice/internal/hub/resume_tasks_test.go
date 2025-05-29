package hub_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/greenplum-db/gpdb/gpservice/pkg/task_utils"

	"github.com/greenplum-db/gpdb/gpservice/idl"
	"github.com/greenplum-db/gpdb/gpservice/internal/hub"
	"github.com/greenplum-db/gpdb/gpservice/testutils"
	"github.gwd.broadcom.net/TNZ/gp-common-go-libs/testhelper"
)

func TestResumeTasks(t *testing.T) {
	testhelper.SetupTestLogger()
	hubServer := hub.New(testutils.CreateDummyServiceConfig(t))

	t.Run("Should error out for empty task list", func(t *testing.T) {
		_, err := hubServer.ResumeTasks(context.Background(), &idl.ResumeTasksRequest{TaskList: []string{}})
		if err == nil {
			t.Fatalf("got %v, expected error", err)
		}

	})

	t.Run("Resume should fail if any initial setup fails", func(t *testing.T) {

		task_utils.LoadTaskConfigurationFile = func(serviceConfigFile string) ([]task_utils.Task, error) {
			return nil, fmt.Errorf("mock error out for validation failure")
		}
		defer task_utils.ResetLoadTaskConfigurationFile()

		_, err := hubServer.ResumeTasks(context.Background(), &idl.ResumeTasksRequest{TaskList: []string{"sample_task1"}})
		if err == nil {
			t.Fatalf("got %v, expected error", err)
		}

	})
}
