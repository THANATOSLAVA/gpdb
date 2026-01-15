package cli_test

import (
	"strings"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/golang/mock/gomock"
	"github.com/greenplum-db/gpdb/gpservice/idl"
	"github.com/greenplum-db/gpdb/gpservice/idl/mock_idl"
	"github.com/greenplum-db/gpdb/gpservice/internal/cli"
	"github.com/greenplum-db/gpdb/gpservice/pkg/gpservice_config"
	"github.com/greenplum-db/gpdb/gpservice/pkg/utils"
	"github.com/greenplum-db/gpdb/gpservice/testutils"
	"github.gwd.broadcom.net/TNZ/gp-common-go-libs/testhelper"
)

func TestDoCallExportTasksRPC(t *testing.T) {
	t.Run("should be successfull return the configuration", func(t *testing.T) {
		_, _, logfile := testhelper.SetupTestLogger()
		resetConf := cli.SetConf(testutils.CreateDummyServiceConfig(t))
		defer resetConf()

		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		client := mock_idl.NewMockHubClient(ctrl)
		client.EXPECT().ExportTasks(
			gomock.Any(),
			gomock.Any(),
		).Return(&idl.ExportTasksReply{
			TaskConfigInYaml: `- name: sample_task1
  pre_hook: echo "Running PreHook"
  cmd:  echo "Running Greenplum Command"
  post_hook: echo "Running posthook"
  schedule: '25 13 * * *'
- name: sample_task2
  pre_hook: echo "Running PreHook"
  cmd:  echo "Running Greenplum Command"
  post_hook: echo "Running posthook"
  schedule: '25 13 * * *'`,
		}, nil)
		gpservice_config.SetConnectToHub(client)
		defer gpservice_config.ResetConnectToHub()

		res, err := cli.DoCallExportTaskConfigRPC()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		expectedStatusOutput := `- name: sample_task1
  pre_hook: echo "Running PreHook"
  cmd:  echo "Running Greenplum Command"
  post_hook: echo "Running posthook"
  schedule: '25 13 * * *'
- name: sample_task2
  pre_hook: echo "Running PreHook"
  cmd:  echo "Running Greenplum Command"
  post_hook: echo "Running posthook"
  schedule: '25 13 * * *'
`
		testutils.AssertLogMessage(t, logfile, `Getting the task configuration content from gpservice server`)
		if !strings.Contains(expectedStatusOutput, res.TaskConfigInYaml) {
			t.Errorf("\nExpected string: %#v \nNot found in: %#v", expectedStatusOutput, res.TaskConfigInYaml)
		}
	})
}

func TestDoExportTaskConfig(t *testing.T) {
	t.Run("should fail if task is not configured", func(t *testing.T) {
		testhelper.SetupTestLogger()
		gpservice_config.IsGPServiceRunning = func(*gpservice_config.Config) bool {
			return true
		}

		utils.System.FileExistsAndIsReadable = func(path string) bool {
			return false
		}
		defer utils.ResetSystemFunctions()

		err := cli.DoExportTaskConfig(nil, nil)
		if err == nil {
			t.Fatalf("Expected error")
		}

		expectedErrMsg := "no tasks have been scheduled. Please run 'gpservice task schedule' to schedule tasks"
		if !strings.Contains(err.Error(), expectedErrMsg) {
			t.Fatalf("Got:%v, Want: %s", err, expectedErrMsg)
		}
	})
}

func TestServiceTaskExportCmd(t *testing.T) {
	t.Run("Successfully returns the task configuration from hub", func(t *testing.T) {
		testhelper.SetupTestLogger()
		resetConf := cli.SetConf(testutils.CreateDummyServiceConfig(t))
		defer resetConf()

		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		expectedStatusOutput := `- name: sample_task1
  pre_hook: echo "Running PreHook"
  cmd:  echo "Running Greenplum Command"
  post_hook: echo "Running posthook"
  schedule: '25 13 * * *'
- name: sample_task2
  pre_hook: echo "Running PreHook"
  cmd:  echo "Running Greenplum Command"
  post_hook: echo "Running posthook"
  schedule: '25 13 * * *'`

		client := mock_idl.NewMockHubClient(ctrl)
		client.EXPECT().ExportTasks(
			gomock.Any(),
			gomock.Any(),
		).Return(&idl.ExportTasksReply{
			TaskConfigInYaml: expectedStatusOutput,
		}, nil)
		gpservice_config.SetConnectToHub(client)
		defer gpservice_config.ResetConnectToHub()

		buffer, writer, resetStdout := testutils.CaptureStdout(t)
		defer resetStdout()

		utils.System.FileExistsAndIsReadable = func(path string) bool {
			return true
		}
		defer utils.ResetSystemFunctions()

		_, err := testutils.ExecuteCobraCommand(t, cli.ExportTaskCmd())
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		_ = writer.Close()
		stdout := <-buffer

		if stdout != (expectedStatusOutput + "\n") {
			t.Fatalf("got\n%s, want\n%s", stdout, expectedStatusOutput)
		}
	})

	t.Run("Successfully returns the task configuration locally if gpservice is not running", func(t *testing.T) {
		testhelper.SetupTestLogger()
		resetConf := cli.SetConf(testutils.CreateDummyServiceConfig(t))
		defer resetConf()

		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		expectedStatusOutput := `- name: sample_task1
  pre_hook: echo "Running PreHook"
  cmd:  echo "Running Greenplum Command"
  post_hook: echo "Running posthook"
  schedule: '25 13 * * *'
- name: sample_task2
  pre_hook: echo "Running PreHook"
  cmd:  echo "Running Greenplum Command"
  post_hook: echo "Running posthook"
  schedule: '25 13 * * *'`

		client := mock_idl.NewMockHubClient(ctrl)
		client.EXPECT().ExportTasks(
			gomock.Any(),
			gomock.Any(),
		).Return(nil, status.Errorf(codes.Unavailable, ""))
		gpservice_config.SetConnectToHub(client)
		defer gpservice_config.ResetConnectToHub()

		buffer, writer, resetStdout := testutils.CaptureStdout(t)
		defer resetStdout()

		utils.System.FileExistsAndIsReadable = func(path string) bool {
			return true
		}
		defer utils.ResetSystemFunctions()

		utils.System.ReadFile = func(name string) ([]byte, error) {
			return []byte(expectedStatusOutput), nil
		}
		defer utils.ResetSystemFunctions()

		_, err := testutils.ExecuteCobraCommand(t, cli.ExportTaskCmd())
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		_ = writer.Close()
		stdout := <-buffer

		if stdout != (expectedStatusOutput + "\n") {
			t.Fatalf("got\n%s, want\n%s", stdout, expectedStatusOutput)
		}
	})
}
