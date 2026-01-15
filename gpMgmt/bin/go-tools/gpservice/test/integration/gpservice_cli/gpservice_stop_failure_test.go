package gpservice_cli

import (
	"os"
	"strings"
	"testing"

	"github.com/greenplum-db/gpdb/gpservice/constants"
	"github.com/greenplum-db/gpdb/gpservice/test/integration/testutils"
)

func TestStopFailsWithoutSvcRunning(t *testing.T) {

	t.Run("stop agents fails when hub is not running", func(t *testing.T) {
		t.Skip()
		testutils.TestSetupInitAndStartService(t, *hostfile)

		result, err := testutils.RunGpserviceStop("--hub")
		if err != nil {
			t.Fatalf("could not stop gpservice error: %v, out: %v", err, result.OutputMsg)
		}

		expectedOut := []string{
			"hub service is unavailable. Failed to stop agent service.",
		}

		result, err = testutils.RunGpserviceStop("--agent")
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

	t.Run("stop services fails when services are not running", func(t *testing.T) {
		t.Skip()
		testutils.TestSetupInitService(t, *hostfile, true, nil)

		expectedOut := "hub service is unavailable. Failed to stop agent service"
		result, err := testutils.RunGpserviceStop()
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

	t.Run("stop hub fails when hub is not running", func(t *testing.T) {
		testutils.TestSetupInitService(t, *hostfile, false, nil)

		expectedOut := "hub service is unavailable. The services may already be stopped"
		result, err := testutils.RunGpserviceStop("--hub")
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

	t.Run("stop agents fails when services are not running", func(t *testing.T) {
		t.Skip()
		testutils.TestSetupInitService(t, *hostfile, true, nil)

		expectedOut := "hub service is unavailable. Failed to stop agent service."
		result, err := testutils.RunGpserviceStop("--agent")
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

	t.Run("stop agents fails when hub service is not running", func(t *testing.T) {
		t.Skip()
		testutils.TestSetupInitAndStartService(t, *hostfile)

		result, err := testutils.RunGpserviceStop("--hub")
		if err != nil {
			t.Fatalf("could not stop hub service. error: %v, out: %v", err, result.OutputMsg)
		}

		expectedOut := "hub service is unavailable. Failed to stop agent service."
		result, err = testutils.RunGpserviceStop("--agent")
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

func TestStopFailureWithoutConfig(t *testing.T) {
	TestCases := []struct {
		name        string
		cliParams   []string
		expectedOut []string
		skip        bool
	}{
		{
			name: "stop services fails when service configuration file is not present",
			expectedOut: []string{
				"gpservice is not initialized",
			},
		},
		{
			name: "stop hub fails when service configuration file is not present",
			cliParams: []string{
				"--hub",
			},
			expectedOut: []string{
				"gpservice is not initialized",
			},
		},
		{
			name: "stop agents fails when service configuration file is not present",
			cliParams: []string{
				"--agent",
			},
			expectedOut: []string{
				"gpservice is not initialized",
			},
			skip: true,
		},
	}
	for _, tc := range TestCases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.skip {
				t.Skip()
			}
			testutils.TestSetupInitAndStartService(t, *hostfile)
			//Keep a copy of config file
			testutils.CopyFile(t, testutils.DefaultConfigurationFile, "/tmp/config.conf")

			err := os.RemoveAll(testutils.DefaultConfigurationFile)
			if err != nil {
				t.Errorf("could not remove config file: %v", err)
			}
			result, err := testutils.RunGpserviceStop(tc.cliParams...)
			if err == nil {
				t.Errorf("\nExpected error Got: %#v", err)
			}
			if result.ExitCode != testutils.ExitCode1 {

				t.Errorf("\nExpected: %#v \nGot: %v", testutils.ExitCode1, result.ExitCode)
			}
			for _, item := range tc.expectedOut {
				if !strings.Contains(result.OutputMsg, item) {
					t.Errorf("\nExpected string: %#v \nNot found in: %#v", item, result.OutputMsg)
				}
			}
			// Copy the file back before calling delete
			testutils.CopyFile(t, "/tmp/config.conf", testutils.DefaultConfigurationFile)
		})
	}
}

func TestStopFailsWithoutCertificates(t *testing.T) {
	TestCases := []struct {
		name        string
		cliParams   []string
		expectedOut []string
		skip        bool
	}{
		{
			name: "stop services fails when certificates are not present",
			expectedOut: []string{
				"error while loading server certificate",
			},
			skip: true,
		},
		{
			name: "stop hub fails when certificates are not present",
			cliParams: []string{
				"--hub",
			},
			expectedOut: []string{
				"error while loading server certificate",
			},
			skip: true,
		},
		{
			name: "stop agents fails when certificates are not present",
			cliParams: []string{
				"--agent",
			},
			expectedOut: []string{
				"error while loading server certificate",
			},
			skip: true,
		},
	}
	for _, tc := range TestCases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.skip {
				t.Skip()
			}
			testutils.TestSetupInitAndStartService(t, *hostfile)

			testutils.CpCfgWithoutCertificates(t, configCopy)

			_ = os.Setenv(constants.GPDBBaseHomeEnv, "/tmp")
			defer func() { _ = os.Unsetenv(constants.GPDBBaseHomeEnv) }()

			result, err := testutils.RunGpserviceStop(tc.cliParams...)
			if err == nil {
				t.Errorf("\nExpected error Got: %#v", err)
			}
			if result.ExitCode != testutils.ExitCode1 {
				t.Errorf("\nExpected: %#v \nGot: %v", testutils.ExitCode1, result.ExitCode)
			}
			for _, item := range tc.expectedOut {
				if !strings.Contains(result.OutputMsg, item) {
					t.Errorf("\nExpected string: %#v \nNot found in: %#v", item, result.OutputMsg)
				}
			}
		})
	}
}

func TestStopFailsWithInvalidOptions(t *testing.T) {
	TestCases := []struct {
		name        string
		cliParams   []string
		expectedOut []string
	}{
		{
			name: "stop command with invalid param shows help",
			cliParams: []string{
				"invalid",
			},
			expectedOut: append([]string{
				"Error: unknown command \"invalid\" for \"gpservice stop\"",
			}, testutils.CommonHelpText...),
		},
	}

	for _, tc := range TestCases {
		t.Run(tc.name, func(t *testing.T) {
			testutils.TestSetupInitAndStartService(t, *hostfile)
			result, err := testutils.RunGpserviceStop(tc.cliParams...)
			if err == nil {
				t.Errorf("\nExpected error Got: %#v", err)
			}
			if result.ExitCode != testutils.ExitCode1 {
				t.Errorf("\nExpected: %#v \nGot: %v", testutils.ExitCode1, result.ExitCode)
			}
			for _, item := range tc.expectedOut {
				if !strings.Contains(result.OutputMsg, item) {
					t.Errorf("\nExpected string: %#v \nNot found in: %#v", item, result.OutputMsg)
				}
			}
		})
	}
}
