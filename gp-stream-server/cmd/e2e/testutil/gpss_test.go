package testutil_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/pivotal/gp-stream-server/cmd/e2e/testutil"
	"github.com/pivotal/gp-stream-server/common"
)

func TestStartDefaultGpssServer(t *testing.T) {
	duration := 5 * time.Second
	ctx, cancel := context.WithTimeout(context.Background(), duration)
	defer cancel()
	var flag = testutil.EmptyFlag()
	flag = testutil.WithGpssArgsPrefix(flag)
	flag = testutil.WithTestCoverprofile(flag, "")
	_, output, err := testutil.StartDefaultGpssServer(ctx, flag)
	if nil != err {
		t.Error(err)
	}
	matchers := testutil.NewMultiMatcher([]testutil.Matcher{
		{Pattern: "gpfdist listening on 0.0.0.0:8080", Expected: 1},
		{Pattern: "gpss listening on :5000", Expected: 1},
	})
	if matchers.MatchAll(output) != true {
		t.Errorf("gpss output doesn't match")
	}
}

func ExampleWaitForAddress() {
	address := ":5000"
	duration := 5 * time.Second
	ctx, cancel := context.WithTimeout(context.Background(), duration)
	defer cancel()
	err := testutil.WaitForAddress(ctx, address)
	fmt.Println(err)
	// output:
	// last error from dialer: dial tcp :5000: connect: connection refused: context deadline exceeded
}

func TestStartDefaultGpssServerNoOutput(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var flag = testutil.EmptyFlag()
	flag = testutil.WithGpssArgsPrefix(flag)
	flag = testutil.WithTestCoverprofile(flag, "")
	_, err := testutil.StartDefaultGpssServerNoOutput(ctx, flag)
	if nil != err {
		t.Error(err)
	}
}

func TestStartGpssServerWithConfigNoOutput(t *testing.T) {
	duration := 5 * time.Second
	ctx, cancel := context.WithTimeout(context.Background(), duration)
	defer cancel()
	sconfig, err := common.GetConfig("")
	if nil != err {
		t.Error(err)
	}
	sconfig.Gpfdist.Port = 1234
	_, err = testutil.StartGpssServerWithConfigNoOutput(ctx, sconfig)
	if nil != err {
		t.Error(err)
	}
	err = testutil.WaitForAddress(ctx, ":1234")
	if nil != err {
		t.Error(err)
	}
}
