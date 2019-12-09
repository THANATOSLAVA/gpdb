package testutil_test

import (
	"context"
	"fmt"
	"time"

	"github.com/pivotal/gp-stream-server/cmd/e2e/testutil"
)

func ExampleStartDefaultGpssServer() {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var flag testutil.Flager = testutil.EmptyFlag()
	flag = testutil.WithGpssArgsPrefix(flag)
	flag = testutil.WithTestCoverprofile(flag, "")
	_, output, err := testutil.StartDefaultGpssServer(ctx, flag)
	fmt.Println(err)
	for out := range output {
		fmt.Println(out)
	}
}

func ExampleWaitForAddress() {
	address := ":5000"
	duration := 5 * time.Second
	ctx, cancel := context.WithTimeout(context.Background(), duration)
	defer cancel()
	err := testutil.WaitForAddress(ctx, address)
	fmt.Println(err)
}
