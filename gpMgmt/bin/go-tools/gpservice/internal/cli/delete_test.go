package cli_test

import (
	"errors"
	"fmt"
	"testing"

	"golang.org/x/crypto/ssh"

	"github.com/golang/mock/gomock"
	"github.com/greenplum-db/gpdb/gpservice/internal/cli"
	"github.com/greenplum-db/gpdb/gpservice/pkg/remote"
	"github.com/greenplum-db/gpdb/gpservice/pkg/utils"
	"github.com/greenplum-db/gpdb/gpservice/testutils"
	"github.gwd.broadcom.net/TNZ/gp-common-go-libs/testhelper"
)

func TestDeleteServices(t *testing.T) {
	dummyConf := testutils.CreateDummyServiceConfig(t)
	resetConf := cli.SetConf(dummyConf)
	defer resetConf()

	cli.SetPlatform(&testutils.MockPlatform{})
	defer cli.ResetPlatform()

	t.Run("does not fail if stopping of services fails", func(t *testing.T) {
		_, _, logfile := testhelper.SetupTestLogger()

		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		mockConns := make(map[string]*ssh.Client)
		for _, host := range dummyConf.Hostnames {
			mockConns[host] = testutils.NewMockSSHClient(t, testutils.SSHSuccess(""))
		}
		remote.SetRemoteClient(mockConns)
		defer remote.ResetRemoteClient()

		_, err := testutils.ExecuteCobraCommand(t, cli.DeleteCmd(), "services")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		testutils.AssertLogMessage(t, logfile, `\[DEBUG\]:-stop services returned error:.* Probably already stopped`)
		testutils.AssertLogMessage(t, logfile, `\[INFO\]:-Successfully deleted hub service`)
	})

	t.Run("fails when removal of gpservice config file fails", func(t *testing.T) {
		_, _, logfile := testhelper.SetupTestLogger()

		mockConns := make(map[string]*ssh.Client)
		for _, host := range dummyConf.Hostnames {
			mockConns[host] = testutils.NewMockSSHClient(t, testutils.SSHFailure(""))
		}
		remote.SetRemoteClient(mockConns)
		defer remote.ResetRemoteClient()

		utils.System.OSExit = func(code int) {}
		defer utils.ResetSystemFunctions()

		_, _ = testutils.ExecuteCobraCommand(t, cli.DeleteCmd())

		expectedErrPrefix := "failed to delete service configuration file"
		testutils.AssertLogMessage(t, logfile, expectedErrPrefix)
	})

	t.Run("fails when hub service deletion fails", func(t *testing.T) {
		_, _, logfile := testhelper.SetupTestLogger()

		expectedErr := errors.New("error")
		cli.SetPlatform(&testutils.MockPlatform{Err: expectedErr})
		defer cli.ResetPlatform()

		utils.System.OSExit = func(code int) {}
		defer utils.ResetSystemFunctions()

		_, _ = testutils.ExecuteCobraCommand(t, cli.DeleteCmd())

		expectedErrPrefix := fmt.Sprint(expectedErr)
		testutils.AssertLogMessage(t, logfile, expectedErrPrefix)
	})
}
