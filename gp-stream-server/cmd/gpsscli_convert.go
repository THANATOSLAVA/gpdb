package cmd

import (
	"context"
	"errors"
	"fmt"

	"github.com/pivotal/gp-stream-server/server/controller"
	"github.com/pivotal/gp-stream-server/services"
	"github.com/spf13/cobra"
)

var (
	errInvalidArgument = errors.New("invalid argument")
)

// convertCmd represents the convert command
var convertCmd = &cobra.Command{
	Use:   "convert <file1.yaml file2.yaml ...| /path/*.yaml>",
	Short: "converts V1/V2 style config yaml file to new style yaml file",
	Long: `when submitting a job, gpss has V1/V2 style config file, but these config files's structure is different from the gpss open proto file.
So we provide a tool to help customers convert V1/V2 config file to new style config file whose structure is the same as the open proto`,
	Args: func(cmd *cobra.Command, args []string) error {
		if len(args) == 0 {
			return errInvalidArgument
		}
		return nil
	},
	Run: func(cmd *cobra.Command, args []string) {
		initGpsscliLogger()
		ctx := context.Background()
		files := args
		ctrl, err := controller.NewServerController(
			&controller.Options{
				Collector: services.NewPseudoJobCollector(),
				JobStore:  services.NewPseudoJobStore(),
			})
		checkErrAndLogExit(err, "init controller failed")
		list, err := ctrl.BatchConvert(ctx, files)
		if nil != err {
			fmt.Printf("convert pattern failed: %v\n", err)
			return
		}
		count := len(list)
		fmt.Printf("convert %v files successfully\n", count)
		for _, l := range list {
			fmt.Println(l)
		}
	},
}

func init() {
	gpsscliCmd.AddCommand(convertCmd)
}
