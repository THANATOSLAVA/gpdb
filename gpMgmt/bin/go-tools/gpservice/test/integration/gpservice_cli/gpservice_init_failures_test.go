package gpservice_cli

import (
	"os"
	"strings"
	"testing"

	"github.com/greenplum-db/gpdb/gpservice/test/integration/testutils"
)

func TestConfigureFailure(t *testing.T) {
	// creating empty hostfile for test
	err := os.WriteFile(mockHostFile, []byte(""), 0644)
	if err != nil {
		t.Errorf("\nUnexpected error while writing mock host file: %s", err)
	}

	var ConfigureFailTestCases = []struct {
		name        string
		cliParams   []string
		expectedOut []string
		skip        bool
	}{
		{
			name:      "configure service with empty value for --host option",
			cliParams: []string{"--host", ""},
			expectedOut: []string{
				"please provide a valid input host name",
			},
			skip: true,
		},
		{
			name:      "configure service with no value for --host option",
			cliParams: []string{"--host"},
			expectedOut: []string{
				"flag needs an argument: --host",
			},
			skip: true,
		},
		{
			name:      "configure service with empty file for --hostfile option",
			cliParams: []string{"--hostfile", "hostlist"},
			expectedOut: []string{
				"no host name found, please provide a valid input host name",
			},
			skip: true,
		},
		{
			name:      "configure service with no value for --hostfile option",
			cliParams: []string{"--hostfile"},
			expectedOut: []string{
				"flag needs an argument: --hostfile",
			},
			skip: true,
		},
		{
			name:      "configure service with non-existing host for --host option",
			cliParams: []string{"--host", "host"},
			expectedOut: []string{
				"could not copy",
			},
			skip: true,
		},
		{
			name:      "configure service with one valid host and invalid host for --host option",
			cliParams: []string{"--host", testutils.DefaultHost, "--host", "invalid"},
			expectedOut: []string{
				"could not copy",
			},
			skip: true,
		},
		{
			name: "configure service without any option",
			expectedOut: []string{
				"Error: at least one of the flags in the group [host hostfile] is required",
			},
			skip: true,
		},
		{
			name:      "configure service with invalid option",
			cliParams: []string{"--invalid"},
			expectedOut: []string{
				"unknown flag: --invalid",
			},
		},
		{
			name: "configure service with both host and hostfile options",
			cliParams: []string{"--host", testutils.DefaultHost,
				"--hostfile", "abc"},
			expectedOut: []string{
				"cannot use --host and --hostfile together",
			},
			skip: true,
		},
		{
			name: "configure service with string value for --agent-port option",
			cliParams: []string{"--host", testutils.DefaultHost,
				"--agent-port", "abc"},
			expectedOut: []string{
				"invalid argument",
			},
			skip: true,
		},
		{
			name: "configure service with string value for --hub-port option",
			cliParams: []string{"--host", testutils.DefaultHost,
				"--hub-port", "abc"},
			expectedOut: []string{
				"invalid argument",
			},
		},
		{
			name: "configure service with no value for --agent-port option",
			cliParams: []string{"--host", testutils.DefaultHost,
				"--agent-port"},
			expectedOut: []string{
				"flag needs an argument: --agent-port",
			},
			skip: true,
		},
		{
			name: "configure service with no value for --hub-port option",
			cliParams: []string{"--host", testutils.DefaultHost,
				"--hub-port"},
			expectedOut: []string{
				"flag needs an argument: --hub-port",
			},
		},
		{
			name: "configure service with no value for log-dir option",
			cliParams: []string{
				"--host", testutils.DefaultHost,
				"--log-dir",
			},
			expectedOut: []string{
				"flag needs an argument: --log-dir",
			},
		},
		{
			name: "configure fails when value for both --agent-port and --hub-port are same",
			cliParams: []string{
				"--host", testutils.DefaultHost,
				"--agent-port", "2000",
				"--hub-port", "2000",
			},
			expectedOut: []string{
				"ERROR: hub port and agent port must be different",
			},
		},
		{
			name: "configure service fails when --gpHome value is invalid",
			cliParams: []string{
				"--host", testutils.DefaultHost,
				"--gphome", "invalid",
			},
			expectedOut: []string{
				"ERROR: gphome path invalid does not exist",
			},
		},
		{
			name: "configure service fails when --gpHome value is empty",
			cliParams: []string{
				"--host", testutils.DefaultHost,
				"--gphome", "",
			},
			expectedOut: []string{
				"ERROR: no value found for gphome, please provide a valid gphome using --gphome or set the GPHOME env variable",
			},
		},
		{
			name: "configure service fails when no value given for --gpHome",
			cliParams: []string{
				"--host", testutils.DefaultHost,
				"--gphome",
			},
			expectedOut: []string{
				"flag needs an argument: --gphome",
			},
		},
		{
			name: "configure fails when value for both --no-tls and --server-certificate params are used",
			cliParams: append([]string{
				"--host", testutils.DefaultHost,
				"--no-tls",
			}, testutils.CertificateParams...),
			expectedOut: []string{
				"cannot specify --no-tls and certificates together. Use either --no-tls for insecure communication or provide " +
					"the certificates using --ca-certificate, --server-certificate and --server-key for secure communication",
			},
			skip: true,
		},
	}

	for _, tc := range ConfigureFailTestCases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.skip {
				t.Skip()
			}
			result, err := testutils.RunGPServiceInit(false, tc.cliParams...)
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

			// check for panic error
			if strings.Contains(result.OutputMsg, "panic") {
				t.Errorf("\nUnexpected string: %#v \nFound in: %#v", "panic", result.OutputMsg)
			}
		})
	}
}

// TODO: Below cases needs to be corrected if the error messages are changed for individual params
func TestConfigureCertificateFailure(t *testing.T) {
	// creating empty hostfile for test
	err := os.WriteFile(mockHostFile, []byte(""), 0644)
	if err != nil {
		t.Errorf("\nUnexpected error while writing mock host file: %s", err)
	}

	var ConfigureFailTestCases = []struct {
		name        string
		cliParams   []string
		expectedOut []string
		skip        bool
	}{

		{
			name: "configure fails when --server-certificate  parameter is missing",
			cliParams: []string{
				"--host", testutils.DefaultHost,
				"--ca-certificate", "/tmp/certificates/ca-cert.pem",
				"--server-key", "/tmp/certificates/server-key.pem",
			},
			expectedOut: []string{
				"Error: if any flags in the group [ca-certificate server-certificate server-key] are set they must all be set; missing [server-certificate]",
			},
			skip: true,
		},
		{
			name: "configure fails when --server-key parameter is missing",
			cliParams: []string{
				"--host", testutils.DefaultHost,
				"--ca-certificate", "/tmp/certificates/ca-cert.pem",
				"--server-certificate", "/tmp/certificates/server-cert.pem",
			},
			expectedOut: []string{
				"Error: if any flags in the group [ca-certificate server-certificate server-key] are set they must all be set; missing [server-key]",
			},
			skip: true,
		},
		{
			name: "configure fails when --ca-certificate parameter is missing",
			cliParams: []string{
				"--host", testutils.DefaultHost,
				"--server-certificate", "/tmp/certificates/server-cert.pem",
				"--server-key", "/tmp/certificates/server-key.pem",
			},
			expectedOut: []string{
				"Error: if any flags in the group [ca-certificate server-certificate server-key] are set they must all be set; missing [ca-certificate]",
			},
			skip: true,
		},
	}
	for _, tc := range ConfigureFailTestCases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.skip {
				t.Skip()
			}
			result, err := testutils.RunGPServiceInit(false, tc.cliParams...)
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
			if strings.Contains(result.OutputMsg, "panic") {
				t.Errorf("\nUnexpected string: %#v \nFound in: %#v", "panic", result.OutputMsg)
			}
		})
	}
}

func TestConfigurationInvalidState(t *testing.T) {

	t.Run("configure service fail if service is already running", func(t *testing.T) {
		testutils.TestSetupInitAndStartService(t, *hostfile)
		result, err := testutils.RunGPServiceInit(false)
		if err == nil {
			t.Errorf("\nExpected error Got: %#v", err)
		}
		if result.ExitCode != testutils.ExitCode1 {
			t.Errorf("\nExpected: %#v \nGot: %v", testutils.ExitCode1, result.ExitCode)
		}

		if !strings.Contains(result.OutputMsg, "Service is already configured and running") {
			t.Errorf("\nExpected string: 'Service is already configured and running' \nNot found in: %#v", result.OutputMsg)
		}
	})

	t.Run("configure service give warning if service is already configured", func(t *testing.T) {
		testutils.TestSetupInitService(t, *hostfile, false, nil)
		result, err := testutils.RunGPServiceInit(false)
		if err != nil {
			t.Errorf("\nUnexpected error: %v, out: %v", err, result.OutputMsg)
		}

		if !strings.Contains(result.OutputMsg, "WARNING: Service is already configured") {
			t.Errorf("\nExpected string: 'WARNING: Service is already configured' \nNot found in: %#v", result.OutputMsg)
		}
	})
}

func TestConfigureInvalidCertificateFailure(t *testing.T) {
	// creating empty hostfile for test
	err := os.WriteFile(mockHostFile, []byte(""), 0644)
	if err != nil {
		t.Errorf("\nUnexpected error while writing mock host file: %s", err)
	}

	t.Run("configure service with invalid certificate tls certificate files returns error", func(t *testing.T) {
		t.Skip()
		cliParams := []string{
			"--host", testutils.DefaultHost,
			"--server-certificate", "/invalid/path/to/server-cert.pem",
			"--server-key", "/invalid/path/to/server-key.pem",
			"--ca-certificate", "/invalid/path/to/ca-cert.pem",
		}
		expectedOut := []string{
			"ERROR: missing ca-certificate file /invalid/path/to/ca-cert.pem. Make sure the file exists and is accessible",
		}
		result, err := testutils.RunGPServiceInit(false, cliParams...)
		if err == nil {
			t.Errorf("expected error, got none")
		}
		if result.ExitCode == 0 {
			t.Errorf("\nExpected: %v \nGot: %v", 1, result.ExitCode)
		}
		for _, item := range expectedOut {
			if !strings.Contains(result.OutputMsg, item) {
				t.Errorf("\nExpected string: %#v \nNot found in: %#v", item, result.OutputMsg)
			}
		}
	})
}
