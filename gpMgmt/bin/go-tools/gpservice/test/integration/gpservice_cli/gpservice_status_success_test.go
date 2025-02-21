package gpservice_cli

import (
	"strings"
	"testing"

	"github.com/greenplum-db/gpdb/gpservice/pkg/gpservice_config"
	"github.com/greenplum-db/gpdb/gpservice/test/integration/testutils"
)

var gpCfg gpservice_config.Config

func TestStatusSuccess(t *testing.T) {
	const (
		gpserviceHub   = "gpservice6_hub"
		gpserviceAgent = "gpservice6_agent"
	)
	var StatusSuccessTestCases = []struct {
		name        string
		cliParams   []string
		expectedOut []string
		serviceName []string
	}{
		//{
		//	name: "status services shows status of hub and agents",
		//	expectedOut: []string{
		//		"ROLE", "HOST", "STATUS", "PID", "UPTIME",
		//		"Hub", "running",
		//		"Agent", "running",
		//	},
		//	serviceName: []string{
		//		gpserviceHub,
		//		gpserviceAgent,
		//	},
		//},
		//{
		//	name: "status services with --verbose cli param",
		//	cliParams: []string{
		//		"--verbose",
		//	},
		//	expectedOut: []string{
		//		"ROLE", "HOST", "STATUS", "PID", "UPTIME",
		//		"Hub", "running",
		//		"Agent", "running",
		//	},
		//	serviceName: []string{
		//		gpserviceHub,
		//		gpserviceAgent,
		//	},
		//},
	}

	for _, tc := range StatusSuccessTestCases {
		t.Run(tc.name, func(t *testing.T) {
			testutils.TestSetupInitAndStartService(t, *hostfile)
			gpCfg = testutils.ParseConfig(t, testutils.DefaultConfigurationFile)

			// Running the gpservice status command
			result, err := testutils.RunGpserviceStatus(tc.cliParams...)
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

			// verify the pid in status is listening on correct port
			statusMap := testutils.ExtractStatusData(result.OutputMsg)
			for _, svc := range tc.serviceName {
				listeningPort := gpCfg.HubPort
				hostPidMap := statusMap["Hub"]
				if svc == gpserviceAgent {
					listeningPort = gpCfg.AgentPort
					hostPidMap = statusMap["Agent"]
				}
				for host, pid := range hostPidMap {
					testutils.VerifyServicePIDOnPort(t, pid, listeningPort, host)
				}
			}
		})
	}
}

func TestStatusSuccessWithoutDefaultService(t *testing.T) {
	t.Run("status services when gp installed with --service-name param", func(t *testing.T) {
		t.Skip()
		params := append(testutils.CertificateParams, []string{"--service-name", "dummySvc"}...)
		testutils.TestSetupInitService(t, *hostfile, false, params)
		result, err := testutils.RunGpserviceStart()
		if err != nil {
			t.Fatalf("failed to start the services: %v, %v", result.OutputMsg, err)
		}

		cliParams := []string{
			"--verbose",
		}
		expectedOut := []string{
			"ROLE", "HOST", "STATUS", "PID", "UPTIME",
			"Hub", "running",
			"Agent", "running",
		}

		gpCfg = testutils.ParseConfig(t, testutils.DefaultConfigurationFile)

		result, err = testutils.RunGpserviceStatus(cliParams...)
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

		// verify the pid in status is listening on correct port
		statusMap := testutils.ExtractStatusData(result.OutputMsg)
		for _, svc := range []string{"dummySvc_hub", "dummySvc_agent"} {
			listeningPort := gpCfg.HubPort
			hostPidMap := statusMap["Hub"]
			if svc == "dummySvc_agent" {
				listeningPort = gpCfg.AgentPort
				hostPidMap = statusMap["Agent"]
			}
			for host, pid := range hostPidMap {
				testutils.VerifyServicePIDOnPort(t, pid, listeningPort, host)
			}
		}

	})

}

func TestStatusSuccessHelp(t *testing.T) {
	TestCases := []struct {
		name        string
		cliParams   []string
		expectedOut []string
	}{
		{
			name: "status command with --help shows help",
			cliParams: []string{
				"--help",
			},
			expectedOut: append([]string{
				"Display status",
			}, testutils.CommonHelpText...),
		},
		{
			name: "status command with -h shows help",
			cliParams: []string{
				"-h",
			},
			expectedOut: append([]string{
				"Display status",
			}, testutils.CommonHelpText...),
		},
	}

	for _, tc := range TestCases {
		t.Run(tc.name, func(t *testing.T) {
			testutils.TestSetupInitAndStartService(t, *hostfile)
			result, err := testutils.RunGpserviceStatus(tc.cliParams...)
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
