package gpservice_cli

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/greenplum-db/gpdb/gpservice/constants"
	"github.com/greenplum-db/gpdb/gpservice/internal/platform"

	"github.com/greenplum-db/gpdb/gpservice/test/integration/testutils"
)

func TestStartGlobalFlagsFailures(t *testing.T) {
	failTestCases := []struct {
		name        string
		cliParams   []string
		expectedOut string
	}{
		{
			name: "starting agents without starting hub will fail",
			cliParams: []string{
				"--agent",
			},
			expectedOut: "Ensure the hub service is running",
		},
	}

	for _, tc := range failTestCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Skip()

			testutils.TestSetupInitService(t, *hostfile, false, nil)

			result, err := testutils.RunGpserviceStart(tc.cliParams...)
			if err == nil {
				t.Errorf("\nExpected error Got: %#v", err)
			}
			if result.ExitCode != testutils.ExitCode1 {
				t.Errorf("\nExpected: %#v \nGot: %v", testutils.ExitCode1, result.ExitCode)
			}
			if !strings.Contains(result.OutputMsg, tc.expectedOut) {
				t.Errorf("\nExpected string: %#v \nNot found in: %#v", tc.expectedOut, result.OutputMsg)
			}

		})
	}
}

func TestStartFailWithoutConfig(t *testing.T) {
	t.Run("starting services without configuration file will fail", func(t *testing.T) {
		testutils.InitService(t, *hostfile, false, nil)

		testutils.CopyFile(t, testutils.DefaultConfigurationFile, "/tmp/config.conf")

		err := os.RemoveAll(testutils.DefaultConfigurationFile)
		if err != nil {
			t.Fatalf("Error removing the default configuration file: %v", err)
		}

		expectedOut := []string{
			"gpservice is not initialized",
		}

		// start services
		result, err := testutils.RunGpserviceStart()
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

		testutils.CopyFile(t, "/tmp/config.conf", testutils.DefaultConfigurationFile)
	})

	// following test is applicable for only linux
	t.Run("starting hub without service file", func(t *testing.T) {
		if p.(platform.GpPlatform).OS != "linux" {
			return
		}
		testutils.InitService(t, *hostfile, false, nil)
		err := testutils.DeleteServiceFiles(p)
		if err != nil {
			t.Errorf("could not delete service files. error: %v", err)
		}

		expectedOut := "failed to start hub service"

		// start hub
		result, err := testutils.RunGpserviceStart("--hub")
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

	t.Run("starting hub without certificates", func(t *testing.T) {
		t.Skip()
		testutils.TestSetupInitService(t, *hostfile, true, nil)
		testutils.CpCfgWithoutCertificates(t, configCopy)

		expectedOut := "error while loading server certificate"

		_ = os.Setenv(constants.GPDBBaseHomeEnv, "/tmp")
		defer func() { _ = os.Unsetenv(constants.GPDBBaseHomeEnv) }()
		result, err := testutils.RunGpserviceStart("--hub")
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

	t.Run("starting agents without certificates", func(t *testing.T) {
		t.Skip()
		testutils.TestSetupInitService(t, *hostfile, true, nil)
		testutils.CpCfgWithoutCertificates(t, configCopy)

		expectedOut := "error while loading server certificate"

		_ = os.Setenv(constants.GPDBBaseHomeEnv, "/tmp")
		defer func() { _ = os.Unsetenv(constants.GPDBBaseHomeEnv) }()

		// start agents
		result, err := testutils.RunGpserviceStart("--agent")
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

	t.Run("starting services without certificates", func(t *testing.T) {
		t.Skip()
		testutils.TestSetupInitService(t, *hostfile, true, nil)
		testutils.CpCfgWithoutCertificates(t, configCopy)

		expectedOut := "error while loading server certificate"

		_ = os.Setenv(constants.GPDBBaseHomeEnv, "/tmp")
		defer func() { _ = os.Unsetenv(constants.GPDBBaseHomeEnv) }()

		// start agents
		result, err := testutils.RunGpserviceStart()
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
}

func TestStartInvalidFlagsFailures(t *testing.T) {
	t.Run("checking status of services command with invalid param shows help", func(t *testing.T) {
		testutils.TestSetupInitService(t, *hostfile, false, nil)
		cliParams := []string{
			"invalid",
		}

		expectedOut := append([]string{
			"Error: unknown command \"invalid\" for \"gpservice start\"",
		}, testutils.CommonHelpText...)

		result, err := testutils.RunGpserviceStart(cliParams...)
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

func TestStartInvalidCertificatePathFailures(t *testing.T) {

	t.Run("checking status of services command with invalid certificate files returns error", func(t *testing.T) {
		t.Skip()
		testCert, err := os.CreateTemp("", "")
		if err != nil {
			t.Fatalf("\nExpected error: %#v", err)
		}
		cliParams := []string{
			"--server-certificate", testCert.Name(),
			"--server-key", testCert.Name(),
			"--ca-certificate", testCert.Name(),
		}

		testutils.TestSetupInitService(t, *hostfile, false, cliParams)

		// Remove certificate files after services initialized
		err = os.Remove(testCert.Name())
		if err != nil {
			t.Fatalf("\nExpected error: %#v", err)
		}

		expectedOut := fmt.Sprintf("failed to start hub service: error while loading server certificate: open %s", testCert.Name())

		result, err := testutils.RunGpserviceStart()
		if err == nil {
			t.Errorf("\nExpected error Got: %#v", err)
		}
		if result.ExitCode != testutils.ExitCode1 {
			t.Errorf("\nExpected: %#v \nGot: %v", testutils.ExitCode1, result.ExitCode)
		}
		if !strings.Contains(result.OutputMsg, expectedOut) {
			t.Fatalf("got %q, want %q", result.OutputMsg, expectedOut)
		}

	})
}
