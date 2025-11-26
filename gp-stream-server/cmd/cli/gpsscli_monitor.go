/*
Copyright © 2021 NAME HERE <EMAIL ADDRESS>

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

	http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/
package cli

import (
	"context"
	cmdcommon "github.com/pivotal/gp-stream-server/cmd/common"

	gpss "github.com/pivotal/gp-stream-server"
	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
	"github.com/spf13/cobra"
)

// monitorCmd represents the monitor command
var monitorCmd = &cobra.Command{
	Use:   "monitor",
	Short: "monitor job",
	Long: `monitoring jobs continuously, return all the jobs' info at the first response
and notify when there was any jobs' status change
to quickly create a Cobra application.`,
	Hidden: true,
	Run: func(cmd *cobra.Command, args []string) {
		initDefaultGpsscliLogger()
		ctx, canl := context.WithCancel(context.Background())
		defer canl()
		conn := grpcDial()
		pclient := api.NewPublicClient(conn)
		req := &api.MonitorJobRequest{}
		client, err := pclient.MonitorJob(ctx, req)
		cmdcommon.CheckErrAndLogExit(err, "Monitor failed")
		for {
			resp, err := client.Recv()
			cmdcommon.CheckErrAndLogExit(err, "Monitor got err")
			gpss.Glogger.Infof("get %v events", len(resp.JobInfos))
			for _, info := range resp.JobInfos {
				gpss.Glogger.Infof("%+v", *info)
			}
		}
	},
}

func init() {
	gpsscliCmd.AddCommand(monitorCmd)
}
