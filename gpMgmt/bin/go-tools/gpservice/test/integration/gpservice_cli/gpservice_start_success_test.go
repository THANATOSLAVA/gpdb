package gpservice_cli

import (
	"strings"
	"testing"

	"github.com/greenplum-db/gpdb/gpservice/constants"
	"github.com/greenplum-db/gpdb/gpservice/internal/platform"
	"github.com/greenplum-db/gpdb/gpservice/test/integration/testutils"
)

func TestStartSuccess(t *testing.T) {

	const (
		gpserviceHub   = "gpservice6_hub"
		gpserviceAgent = "gpservice6_agent"
	)

	hosts := testutils.GetHostListFromFile(*hostfile)

	t.Run("start hub successfully", func(t *testing.T) {
		testutils.TestSetupInitService(t, *hostfile, false, nil)
		cliParams := []string{"--hub"}
		expectedOut := []string{"Hub service started successfully"}

		runStartCmdAndCheckOutput(t, cliParams, expectedOut)
		// check if service is running
		status, _ := testutils.GetSvcStatusOnHost(p.(platform.GpPlatform), gpserviceHub, hosts[0])
		testutils.VerifyServicePIDOnPort(t, status.OutputMsg, constants.DefaultHubPort, hosts[0])
	})

	t.Run("start hub and agents successfully", func(t *testing.T) {
		t.Skip()
		testutils.TestSetupInitService(t, *hostfile, true, nil)

		expectedOut := []string{
			"Hub service started successfully",
			"Agent service started successfully",
		}
		runStartCmdAndCheckOutput(t, nil, expectedOut)
		// check if service is running
		for _, svc := range []string{gpserviceHub, gpserviceAgent} {
			listeningPort := constants.DefaultHubPort
			hostList := hosts[:1]
			if svc == gpserviceAgent {
				listeningPort = constants.DefaultAgentPort
				hostList = hosts
			}
			for _, host := range hostList {
				status, _ := testutils.GetSvcStatusOnHost(p.(platform.GpPlatform), svc, host)
				testutils.VerifyServicePIDOnPort(t, status.OutputMsg, listeningPort, host)
			}
		}
	})

	//need to check if this is expected message, message coming as "Hub started successfully"

	t.Run("start hub after gpservice configure with --service-name param", func(t *testing.T) {
		t.Skip()
		svcName := "dummySvc"
		agentSvc := svcName + "_agent"
		hubSvc := svcName + "_hub"

		testutils.TestSetupInitService(t, *hostfile, true, []string{"--service-name", svcName})

		expectedOut := []string{
			"Hub service started successfully",
			"Agent service started successfully",
		}
		runStartCmdAndCheckOutput(t, nil, expectedOut)
		// check if service is running
		for _, svc := range []string{hubSvc, agentSvc} {
			listeningPort := constants.DefaultHubPort
			hostList := hosts[:1]
			if svc == agentSvc {
				listeningPort = constants.DefaultAgentPort
				hostList = hosts
			}
			for _, host := range hostList {
				status, _ := testutils.GetSvcStatusOnHost(p.(platform.GpPlatform), svc, host)
				testutils.VerifyServicePIDOnPort(t, status.OutputMsg, listeningPort, host)
			}
		}
	})

	t.Run("start services with --verbose param shows sevice status", func(t *testing.T) {
		t.Skip()
		testutils.TestSetupInitService(t, *hostfile, false, nil)

		cliParams := []string{"--verbose"}
		expectedOut := []string{
			"Hub service started successfully",
			"Agent service started successfully",
			"ROLE", "HOST", "STATUS", "PID", "UPTIME",
		}

		runStartCmdAndCheckOutput(t, cliParams, expectedOut)
		// check if service is running
		for _, svc := range []string{gpserviceHub, gpserviceAgent} {
			listeningPort := constants.DefaultHubPort
			hostList := hosts[:1]
			if svc == gpserviceAgent {
				listeningPort = constants.DefaultAgentPort
				hostList = hosts
			}
			for _, host := range hostList {
				status, _ := testutils.GetSvcStatusOnHost(p.(platform.GpPlatform), svc, host)
				testutils.VerifyServicePIDOnPort(t, status.OutputMsg, listeningPort, host)
			}
		}
	})

	t.Run("start hub with --verbose param shows hub status", func(t *testing.T) {
		testutils.TestSetupInitService(t, *hostfile, false, nil)

		cliParams := []string{"--hub", "--verbose"}
		expectedOut := []string{"Hub service started successfully", "Hub", "running"}

		runStartCmdAndCheckOutput(t, cliParams, expectedOut)
		// check if service is running
		status, _ := testutils.GetSvcStatusOnHost(p.(platform.GpPlatform), gpserviceHub, hosts[0])
		testutils.VerifyServicePIDOnPort(t, status.OutputMsg, constants.DefaultHubPort, hosts[0])

	})
}

func TestStartSuccessHelp(t *testing.T) {
	TestCases := []struct {
		name        string
		cliParams   []string
		expectedOut []string
	}{
		{
			name: "start command with --help params shows help",
			cliParams: []string{
				"--help",
			},
			expectedOut: append([]string{
				"Start the hub service",
			}, testutils.CommonHelpText...),
		},
		{
			name: "start command with -h params shows help",
			cliParams: []string{
				"-h",
			},
			expectedOut: append([]string{
				"Start the hub service",
			}, testutils.CommonHelpText...),
		},
	}
	for _, tc := range TestCases {
		t.Run(tc.name, func(t *testing.T) {
			runStartCmdAndCheckOutput(t, tc.cliParams, tc.expectedOut)
		})
	}
}

func runStartCmdAndCheckOutput(t *testing.T, input []string, output []string) {
	result, err := testutils.RunGpserviceStart(input...)
	// check for the command result
	if err != nil {
		t.Errorf("\nUnexpected error: %#v", err)
	}
	if result.ExitCode != 0 {
		t.Errorf("\nExpected: %v \nGot: %v", 0, result.ExitCode)
	}
	for _, item := range output {
		if !strings.Contains(result.OutputMsg, item) {
			t.Errorf("\nExpected string: %#v \nNot found in: %#v", item, result.OutputMsg)
		}
	}
}
