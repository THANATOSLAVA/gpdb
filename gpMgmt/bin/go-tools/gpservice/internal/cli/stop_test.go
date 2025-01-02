package cli_test

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/greenplum-db/gpdb/gpservice/testutils"

	"github.com/golang/mock/gomock"

	"github.com/greenplum-db/gpdb/gpservice/idl"
	"github.com/greenplum-db/gpdb/gpservice/idl/mock_idl"
	"github.com/greenplum-db/gpdb/gpservice/internal/cli"
	"github.com/greenplum-db/gpdb/gpservice/pkg/gpservice_config"
	"github.com/greenplum-db/gpdb/gpservice/pkg/utils"
	"github.gwd.broadcom.net/TNZ/gp-common-go-libs/testhelper"
)

func TestStopCmd(t *testing.T) {
	t.Run("stops only the hub service", func(t *testing.T) {
		_, _, logfile := testhelper.SetupTestLogger()

		cli.SetPlatform(&testutils.MockPlatform{})
		defer cli.ResetPlatform()

		resetConf := cli.SetConf(testutils.CreateDummyServiceConfig(t))
		defer resetConf()

		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		client := mock_idl.NewMockHubClient(ctrl)
		client.EXPECT().Stop(
			gomock.Any(),
			gomock.Any(),
		).Return(&idl.StopHubReply{}, nil)
		gpservice_config.SetConnectToHub(client)
		defer gpservice_config.ResetConnectToHub()

		_, err := testutils.ExecuteCobraCommand(t, cli.StopCmd(), "--hub")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		testutils.AssertLogMessage(t, logfile, `\[INFO\]:-Hub service stopped successfully`)
		testutils.AssertLogMessageNotPresent(t, logfile, `\[INFO\]:-Agent service stopped successfully`)
	})

	t.Run("stops only the agent service", func(t *testing.T) {
		t.Skip()
		_, _, logfile := testhelper.SetupTestLogger()

		resetConf := cli.SetConf(testutils.CreateDummyServiceConfig(t))
		defer resetConf()

		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		client := mock_idl.NewMockHubClient(ctrl)
		client.EXPECT().StopAgents(
			gomock.Any(),
			gomock.Any(),
		).Return(&idl.StopAgentsReply{}, nil)
		gpservice_config.SetConnectToHub(client)
		defer gpservice_config.ResetConnectToHub()

		_, err := testutils.ExecuteCobraCommand(t, cli.StopCmd(), "--agent")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		testutils.AssertLogMessage(t, logfile, `\[INFO\]:-Agent service stopped successfully`)
		testutils.AssertLogMessageNotPresent(t, logfile, `\[INFO\]:-Hub service stopped successfully`)
	})

	t.Run("stops both hub and agent", func(t *testing.T) {
		t.Skip()
		_, _, logfile := testhelper.SetupTestLogger()

		cli.SetPlatform(&testutils.MockPlatform{})
		defer cli.ResetPlatform()

		resetConf := cli.SetConf(testutils.CreateDummyServiceConfig(t))
		defer resetConf()

		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		client := mock_idl.NewMockHubClient(ctrl)
		client.EXPECT().Stop(
			gomock.Any(),
			gomock.Any(),
		).Return(&idl.StopHubReply{}, nil)
		client.EXPECT().StopAgents(
			gomock.Any(),
			gomock.Any(),
		).Return(&idl.StopAgentsReply{}, nil)
		gpservice_config.SetConnectToHub(client)
		defer gpservice_config.ResetConnectToHub()

		_, err := testutils.ExecuteCobraCommand(t, cli.StopCmd())
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		testutils.AssertLogMessage(t, logfile, `\[INFO\]:-Hub service stopped successfully`)
		testutils.AssertLogMessage(t, logfile, `\[INFO\]:-Agent service stopped successfully`)
	})

	t.Run("returns error when fails to stop the hub service", func(t *testing.T) {
		_, _, logfile := testhelper.SetupTestLogger()

		resetConf := cli.SetConf(testutils.CreateDummyServiceConfig(t))
		defer resetConf()

		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		utils.System.OSExit = func(code int) {}
		defer utils.ResetSystemFunctions()

		expectedErr := errors.New("error")
		client := mock_idl.NewMockHubClient(ctrl)

		client.EXPECT().Stop(
			gomock.Any(),
			gomock.Any(),
		).Return(&idl.StopHubReply{}, expectedErr)
		gpservice_config.SetConnectToHub(client)
		defer gpservice_config.ResetConnectToHub()

		testutils.ExecuteCobraCommand(t, cli.StopCmd(), "--hub") // nolint

		expected := fmt.Sprintf(`\[ERROR\]:-failed to stop hub service: %v`, expectedErr)
		testutils.AssertLogMessage(t, logfile, expected)
	})

	t.Run("returns error when hub service does not stop stop within the timeout", func(t *testing.T) {
		_, _, logfile := testhelper.SetupTestLogger()

		cli.SetPlatform(&testutils.MockPlatform{
			HubServiceActive: true,
		})
		defer cli.ResetPlatform()

		resetConf := cli.SetConf(testutils.CreateDummyServiceConfig(t))
		defer resetConf()

		utils.System.OSExit = func(code int) {}
		utils.System.TimeAfter = func(d time.Duration) <-chan time.Time {
			return time.NewTimer(100 * time.Millisecond).C
		}
		defer utils.ResetSystemFunctions()

		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		client := mock_idl.NewMockHubClient(ctrl)
		client.EXPECT().Stop(
			gomock.Any(),
			gomock.Any(),
		).Return(&idl.StopHubReply{}, nil)
		gpservice_config.SetConnectToHub(client)
		defer gpservice_config.ResetConnectToHub()

		_, err := testutils.ExecuteCobraCommand(t, cli.StopCmd(), "--hub")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		testutils.AssertLogMessage(t, logfile, `\[ERROR\]:-timeout reached: hub service did not stop in time`)
	})

	t.Run("returns error when fails to stop the agent service", func(t *testing.T) {
		t.Skip()
		_, _, logfile := testhelper.SetupTestLogger()

		resetConf := cli.SetConf(testutils.CreateDummyServiceConfig(t))
		defer resetConf()

		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		utils.System.OSExit = func(code int) {}
		defer utils.ResetSystemFunctions()

		expectedErr := errors.New("error")
		client := mock_idl.NewMockHubClient(ctrl)
		client.EXPECT().StopAgents(
			gomock.Any(),
			gomock.Any(),
		).Return(&idl.StopAgentsReply{}, expectedErr)
		client.EXPECT().Stop(
			gomock.Any(),
			gomock.Any(),
		).Times(0)
		gpservice_config.SetConnectToHub(client)
		defer gpservice_config.ResetConnectToHub()

		testutils.ExecuteCobraCommand(t, cli.StopCmd()) // nolint

		expected := fmt.Sprintf(`\[ERROR\]:-failed to stop agent service: %v`, expectedErr)
		testutils.AssertLogMessage(t, logfile, expected)
	})
}
