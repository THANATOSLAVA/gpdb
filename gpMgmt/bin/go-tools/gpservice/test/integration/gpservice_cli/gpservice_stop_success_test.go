package gpservice_cli

import (
	"strings"
	"testing"

	"github.com/greenplum-db/gpdb/gpservice/internal/platform"

	"github.com/greenplum-db/gpdb/gpservice/test/integration/testutils"
)

func TestStopSuccess(t *testing.T) {
	hosts := testutils.GetHostListFromFile(*hostfile)

	const (
		gpserviceHub   = "gpservice6_hub"
		gpserviceAgent = "gpservice6_agent"
	)

	t.Run("stop services successfully", func(t *testing.T) {
		t.Skip()
		testutils.TestSetupInitAndStartService(t, *hostfile)

		expectedOut := []string{
			"Agent service stopped successfully",
			"Hub service stopped successfully",
		}

		// Running the gpservice stop command for services
		result, err := testutils.RunGpserviceStop()
		// check for command result
		if err != nil {
			t.Errorf("\nUnexpected error: %#v", err)
		}
		if result.ExitCode != 0 {
			t.Errorf("\nExpected: %v \nGot: %v", 0, result.ExitCode)
		}
		for _, item := range expectedOut {
			if !strings.Contains(result.OutputMsg, item) {
				t.Errorf("\nExpected string: %#v \nNot found in: %#v", item, result.OutputMsg)
			}
		}

		// check if service is not running
		for _, svc := range []string{gpserviceHub, gpserviceAgent} {
			hostList := hosts[:1]
			if svc == gpserviceAgent {
				hostList = hosts
			}
			for _, host := range hostList {
				status, _ := testutils.GetSvcStatusOnHost(p.(platform.GpPlatform), svc, host)
				testutils.VerifySvcNotRunning(t, status.OutputMsg)
			}
		}
	})

	t.Run("stop hub successfully", func(t *testing.T) {
		testutils.TestSetupInitAndStartService(t, *hostfile)

		expectedOut := "Hub service stopped successfully"

		// Running the gp stop command for hub
		result, err := testutils.RunGpserviceStop("--hub")
		// check for command result
		if err != nil {
			t.Errorf("\nUnexpected error: %#v", err)
		}
		if result.ExitCode != 0 {
			t.Errorf("\nExpected: %v \nGot: %v", 0, result.ExitCode)
		}
		if !strings.Contains(result.OutputMsg, expectedOut) {
			t.Errorf("\nExpected string: %#v \nNot found in: %#v", expectedOut, result.OutputMsg)
		}

		// check if service is not running
		status, err := testutils.GetSvcStatusOnHost(p.(platform.GpPlatform), gpserviceHub, hosts[0])
		if err != nil {
			t.Errorf("\nUnexpected error: %v, out: %v", err, status.OutputMsg)
		}
		testutils.VerifySvcNotRunning(t, status.OutputMsg)
	})

	t.Run("stop agents successfully", func(t *testing.T) {
		t.Skip()
		testutils.TestSetupInitAndStartService(t, *hostfile)

		expectedOut := "Agent service stopped successfully"

		// Running the gp stop command for agents
		result, err := testutils.RunGpserviceStop("--agent")
		// check for command result
		if err != nil {
			t.Errorf("\nUnexpected error: %#v", err)
		}
		if result.ExitCode != 0 {
			t.Errorf("\nExpected: %v \nGot: %v", 0, result.ExitCode)
		}
		if !strings.Contains(result.OutputMsg, expectedOut) {
			t.Errorf("\nExpected string: %#v \nNot found in: %#v", expectedOut, result.OutputMsg)
		}

		// check if service is not running
		for _, host := range hosts {
			status, _ := testutils.GetSvcStatusOnHost(p.(platform.GpPlatform), "gp_agent", host)
			testutils.VerifySvcNotRunning(t, status.OutputMsg)
		}

		result, err = testutils.RunGpserviceStop("--hub")
		if err != nil {
			t.Errorf("\nUnexpected error: %v, out: %v", err, result.OutputMsg)
		}
	})

	t.Run("stop services command with --verbose shows status details", func(t *testing.T) {
		testutils.TestSetupInitAndStartService(t, *hostfile)

		cliParams := []string{
			"--verbose",
		}
		expectedOut := []string{
			"Hub service stopped successfully",
		}

		result, err := testutils.RunGpserviceStop(cliParams...)
		// check for command result
		if err != nil {
			t.Errorf("\nUnexpected error: %#v", err)
		}
		if result.ExitCode != 0 {
			t.Errorf("\nExpected: %v \nGot: %v", 0, result.ExitCode)
		}
		for _, item := range expectedOut {
			if !strings.Contains(result.OutputMsg, item) {
				t.Errorf("\nExpected string: %#v \nNot found in: %#v", item, result.OutputMsg)
			}
		}

		// check if service is not running
		for _, svc := range []string{"gp_hub"} {
			hostList := hosts[:1]
			for _, host := range hostList {
				status, _ := testutils.GetSvcStatusOnHost(p.(platform.GpPlatform), svc, host)
				testutils.VerifySvcNotRunning(t, status.OutputMsg)
			}
		}
	})
}

func TestStopSuccessHelp(t *testing.T) {
	TestCases := []struct {
		name        string
		cliParams   []string
		expectedOut []string
	}{
		{
			name: "stop command with --help shows help",
			cliParams: []string{
				"--help",
			},
			expectedOut: append([]string{
				"Stop the hub service",
			}, testutils.CommonHelpText...),
		},
		{
			name: "stop command with -h shows help",
			cliParams: []string{
				"-h",
			},
			expectedOut: append([]string{
				"Stop the hub service",
			}, testutils.CommonHelpText...),
		},
	}
	for _, tc := range TestCases {
		t.Run(tc.name, func(t *testing.T) {
			testutils.TestSetupInitAndStartService(t, *hostfile)
			result, err := testutils.RunGpserviceStop(tc.cliParams...)
			// check for command result
			if err != nil {
				t.Errorf("\nUnexpected error: %#v", err)
			}
			if result.ExitCode != 0 {
				t.Errorf("\nExpected: %v \nGot: %v", 0, result.ExitCode)
			}
			for _, item := range tc.expectedOut {
				if !strings.Contains(result.OutputMsg, item) {
					t.Errorf("\nExpected string: %#v \nNot found in: %#v", item, result.OutputMsg)
				}
			}
		})
	}
}
