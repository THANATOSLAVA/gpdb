package gpservice_cli

import (
	"os"
	"strings"
	"testing"

	"github.com/greenplum-db/gpdb/gpservice/test/integration/testutils"
)

func TestDeleteFailure(t *testing.T) {

	t.Run("delete services fails when services are not configured", func(t *testing.T) {
		expectedOut := []string{"gpservice is not initialized"}

		result, err := testutils.RunGpServiceDelete()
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

	t.Run("delete services fails when config file does not exist", func(t *testing.T) {
		testutils.TestSetupInitService(t, *hostfile, false, nil)

		expectedOut := []string{"gpservice is not initialized"}

		//Remove configuration file
		testutils.CopyFile(t, testutils.DefaultConfigurationFile, "/tmp/config.conf")

		err := os.RemoveAll(testutils.DefaultConfigurationFile)
		if err != nil {
			t.Errorf("\nUnexpected error: %v", err)
		}

		result, err := testutils.RunGpServiceDelete()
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

	//t.Run("delete services fails without hub service file", func(t *testing.T) {
	//
	//	testutils.TestSetupInitService(t, *hostfile, true, nil)
	//
	//	expectedOut := []string{"could not remove hub service"}
	//
	//	testutils.DisableAndDeleteHubServiceFile(t, p, "gpservice_hub")
	//
	//	result, err := testutils.RunGpServiceDelete()
	//	if err == nil {
	//		t.Errorf("\nExpected error Got: %#v", err)
	//	}
	//	if result.ExitCode != testutils.ExitCode1 {
	//		t.Errorf("\nExpected: %#v \nGot: %v", testutils.ExitCode1, result.ExitCode)
	//	}
	//	for _, item := range expectedOut {
	//		if !strings.Contains(result.OutputMsg, item) {
	//			t.Errorf("\nExpected string: %#v \nNot found in: %#v", item, result.OutputMsg)
	//		}
	//	}
	//})
	//
	//t.Run("delete services fails without agent service file", func(t *testing.T) {
	//  FIXME: TODO
	//	testutils.InitService(t, *hostfile, testutils.CertificateParams)
	//
	//	expectedOut := []string{"could not remove agent service"}
	//
	//	testutils.DisableAndDeleteAgentServiceFile(t, p, "gpservice_agent")
	//
	//	result, err := testutils.RunGpServiceDelete()
	//	if err == nil {
	//		t.Errorf("\nExpected error Got: %#v", err)
	//	}
	//	if result.ExitCode != testutils.ExitCode1 {
	//		t.Errorf("\nExpected: %#v \nGot: %v", testutils.ExitCode1, result.ExitCode)
	//	}
	//	for _, item := range expectedOut {
	//		if !strings.Contains(result.OutputMsg, item) {
	//			t.Errorf("\nExpected string: %#v \nNot found in: %#v", item, result.OutputMsg)
	//		}
	//	}
	//})
}
