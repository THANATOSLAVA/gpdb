package agent_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/greenplum-db/gpdb/gpservice/idl"
	"github.com/greenplum-db/gpdb/gpservice/internal/agent"
	"github.com/greenplum-db/gpdb/gpservice/pkg/utils"
	"github.gwd.broadcom.net/TNZ/gp-common-go-libs/testhelper"
)

func TestGetHostName(t *testing.T) {
	testhelper.SetupTestLogger()
	agentServer := agent.New(agent.Config{
		GpHome: "gpHome",
	})

	t.Run("returns error when error getting hostname", func(t *testing.T) {
		testStr := "test error"
		defer utils.ResetSystemFunctions()
		utils.System.GetHostName = func() (name string, err error) {
			return "", errors.New(testStr)
		}

		_, err := agentServer.GetHostName(context.Background(), &idl.GetHostNameRequest{})
		if err == nil || !strings.Contains(err.Error(), testStr) {
			t.Fatalf("Got:%v, Expected:%s", err, testStr)
		}
	})

	t.Run("returns correct hostname", func(t *testing.T) {
		testStr := "test_hostname"
		defer utils.ResetSystemFunctions()
		utils.System.GetHostName = func() (name string, err error) {
			return testStr, nil
		}

		reply, err := agentServer.GetHostName(context.Background(), &idl.GetHostNameRequest{})
		if err != nil {
			t.Fatalf("Got:%v, Expected:no error", err)
		}
		if reply.Hostname != testStr {
			t.Fatalf("Got:%s, Expected:%s", reply.Hostname, testStr)
		}
	})
}
