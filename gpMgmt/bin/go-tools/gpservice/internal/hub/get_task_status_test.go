package hub_test

import (
	"context"

	"github.com/greenplum-db/gpdb/gpservice/pkg/task_utils"

	"github.com/greenplum-db/gpdb/gpservice/idl"
	"github.com/greenplum-db/gpdb/gpservice/internal/hub"
	"github.com/greenplum-db/gpdb/gpservice/testutils"
	"github.gwd.broadcom.net/TNZ/gp-common-go-libs/testhelper"

	"reflect"
	"testing"
)

func TestGetTaskStatus(t *testing.T) {
	testhelper.SetupTestLogger()

	t.Run("GetTaskStatus should give Not Started for task that are still waiting for 1st run", func(t *testing.T) {
		hubServer := hub.New(testutils.CreateDummyServiceConfig(t))

		taskData := hub.NewTaskDescriptor()
		(*taskData.TaskCmdStatus)[0].NextScheduledTime = "12:45 12"
		taskData.TaskConfigOptions.Name = "sample_task1"
		taskData.ScheduleState = task_utils.SCHEDULED
		err := hubServer.AddTaskToTaskRegistryList("sample_task1", taskData)
		if err != nil {
			t.Fatalf("got %v, expected no error", err)
		}

		req := idl.GetTaskStatusRequest{DetailedStatus: false}
		status, err := hubServer.GetTaskStatus(context.Background(), &req)
		if err != nil {
			t.Fatalf("got %v, expected no error", err)
		}

		expectedStatus := []*idl.TaskExecutionStatus{
			{Name: "sample_task1",
				ScheduleState:          "Scheduled",
				CurrentExecutionStatus: "Not Started",
				PreHookStatus: &idl.TaskCommandStatus{
					Status: "NA",
					Pid:    -1,
				},
				GpCmdStatus: &idl.TaskCommandStatus{
					Status: "NA",
					Pid:    -1,
				},
				PostHookStatus: &idl.TaskCommandStatus{
					Status: "NA",
					Pid:    -1,
				},
				LastTriggeredTime: "NA",
				NextScheduledTime: "NA",
				StartTime:         "NA",
				EndTime:           "NA",
				RunID:             -1,
			},
		}

		// assert the status
		if !reflect.DeepEqual(status.TaskStatus["sample_task1"].RunInstanceList, expectedStatus) {
			t.Fatalf("got %v, expected %v", status.TaskStatus["sample_task1"].RunInstanceList, expectedStatus)
		}
	})
}
