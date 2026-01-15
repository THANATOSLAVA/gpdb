package gpservice_cli

import (
	"os"
	"strings"
	"testing"

	"github.com/greenplum-db/gpdb/gpservice/constants"
	"github.com/greenplum-db/gpdb/gpservice/test/integration/testutils"
)

func TestStatusFailures(t *testing.T) {
	t.Run("checking service status without configuration file will fail", func(t *testing.T) {
		testutils.TestSetupInitAndStartService(t, *hostfile)

		testutils.CopyFile(t, testutils.DefaultConfigurationFile, "/tmp/config.conf")

		err := os.RemoveAll(testutils.DefaultConfigurationFile)
		if err != nil {
			t.Errorf("\nUnexpected error: %v", err)
		}

		expectedOut := "gpservice is not initialized"

		result, err := testutils.RunGpserviceStatus()
		if err == nil {
			t.Errorf("\nExpected error Got: %#v", err)
		}
		if result.ExitCode != testutils.ExitCode1 {
			t.Errorf("\nExpected: %#v \nGot: %v", testutils.ExitCode1, result.ExitCode)
		}
		if !strings.Contains(result.OutputMsg, expectedOut) {
			t.Errorf("\nExpected string: %#v \nNot found in: %#v", expectedOut, result.OutputMsg)
		}

		testutils.CopyFile(t, "/tmp/config.conf", testutils.DefaultConfigurationFile)
	})

	t.Run("checking status of services after stopping hub will fail", func(t *testing.T) {
		testutils.TestSetupInitAndStartService(t, *hostfile)

		result, err := testutils.RunGpserviceStop("--hub")
		if err != nil {
			t.Errorf("\nUnexpected error: %v, out: %v", err, result.OutputMsg)
		}

		expectedOut := []string{
			"Hub", "not running", "0",
		}

		result, err = testutils.RunGpserviceStatus()
		if err != nil {
			t.Errorf("\nUnexpected error: %#v", err)
		}

		for _, item := range expectedOut {
			if !strings.Contains(result.OutputMsg, item) {
				t.Errorf("\nExpected string: %#v \nNot found in: %#v", item, result.OutputMsg)
			}
		}
	})

	t.Run("checking status of services without certificates", func(t *testing.T) {
		t.Skip()
		testutils.TestSetupInitAndStartService(t, *hostfile)

		testutils.CpCfgWithoutCertificates(t, configCopy)

		expectedOut := "error while loading server certificate"

		_ = os.Setenv(constants.GPDBBaseHomeEnv, "/tmp")
		defer func() { _ = os.Unsetenv(constants.GPDBBaseHomeEnv) }()

		result, err := testutils.RunGpserviceStatus()
		if err == nil {
			t.Errorf("\nExpected error Got: %#v", err)
		}
		if result.ExitCode != testutils.ExitCode1 {
			t.Errorf("\nExpected: %#v \nGot: %v", testutils.ExitCode1, result.ExitCode)
		}
		if !strings.Contains(result.OutputMsg, expectedOut) {
			t.Errorf("\nExpected string: %#v \nNot found in: %#v", expectedOut, result.OutputMsg)
		}
	})

	t.Run("checking status of services command with invalid param shows help", func(t *testing.T) {
		testutils.TestSetupInitAndStartService(t, *hostfile)
		cliParams := []string{
			"invalid",
		}

		expectedOut := append([]string{
			"Error: unknown command \"invalid\" for \"gpservice status\"",
		}, testutils.CommonHelpText...)

		result, err := testutils.RunGpserviceStatus(cliParams...)
		if err == nil {
			t.Errorf("\nExpected error Got: %#v", err)
		}
		if result.ExitCode != testutils.ExitCode1 {
			t.Errorf("\nExpected: %#v \nGot: %v", testutils.ExitCode1, result.ExitCode)
		}
		for _, item := range expectedOut {
			if !strings.Contains(result.OutputMsg, item) {
				t.Errorf("\nExpected string: %#v \nNot found in: %#v", item, result.OutputMsg)
			}
		}
	})
}
