package main

import (
	"context"
	"errors"
	"fmt"
	"github.com/greenplum-db/gp-common-go-libs/gplog"
	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
	pkgerrors "github.com/pkg/errors"
	"github.com/spf13/cobra"
	"google.golang.org/grpc"
)

var WaitCmd = &cobra.Command{
	Use:   "wait [job ID]",
	Short: "Wait a gpss job until stop",
	Args: func(cmd *cobra.Command, args []string) error {
		if len(args) != 1 {
			return errors.New("wait command needs a job ID")
		}
		return nil
	},
	Run: func(cmd *cobra.Command, args []string) {
		setup()

		addr := fmt.Sprintf("%v:%v", gpssHost, gpssPort)
		conn, err := grpc.Dial(addr, grpc.WithInsecure())
		gplog.FatalOnError(err)
		client := api.NewGpkafkaClient(conn)
		jobID := args[0]
		res, err := client.WaitJob(context.Background(), &api.WaitJobRequest{JobId: jobID})
		gplog.FatalOnError(err)
		status := res.Status
		gplog.Debug("Wait a job: %v, status %v", jobID, status.Code)
		if status.Msg != "" {
			gplog.Fatal(pkgerrors.Errorf("Wait job errMsg: %s", status.Msg), "")
		}
	},
}
