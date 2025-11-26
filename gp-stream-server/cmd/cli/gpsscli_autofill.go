package cli

import (
	"context"
	"errors"
	"fmt"
	cmdcommon "github.com/pivotal/gp-stream-server/cmd/common"
	"os"

	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
	"github.com/spf13/cobra"
	"google.golang.org/grpc"
)

var errAutofillInvalidArgs = errors.New("invalid args for autofill command")

var autofillCmd = &cobra.Command{
	Use:   "autofill <job yaml config file>",
	Short: "Autofill outputs mappings section for job yaml config file",
	Args: func(cmd *cobra.Command, args []string) error {
		if len(args) != 1 {
			return errAutofillInvalidArgs
		}
		return nil
	},
	Run: func(cmd *cobra.Command, args []string) {
		initDefaultGpsscliLogger()
		var (
			conn   *grpc.ClientConn
			client api.PublicClient
			bs     []byte
			err    error
		)
		conn = grpcDial()
		client = api.NewPublicClient(conn)
		bs, err = os.ReadFile(args[0])
		cmdcommon.CheckErrAndLogExit(err, "autofill job failed")

		req := &api.AutofillJobRequest{
			YamlContent: string(bs),
		}
		res, err := client.AutofillJob(context.Background(), req)
		cmdcommon.CheckErrAndLogExit(err, "autofill job failed")
		fmt.Println(res.YamlContent)
	},
}

func init() {
	gpsscliCmd.AddCommand(autofillCmd)
}
