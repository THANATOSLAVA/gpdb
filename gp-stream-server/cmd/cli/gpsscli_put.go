package cli

import (
	"bytes"
	"context"
	"fmt"
	cmdcommon "github.com/pivotal/gp-stream-server/cmd/common"
	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
	"github.com/pivotal/gp-stream-server/utils/dataapi"
	"github.com/spf13/cobra"
	"os"
	"strings"
	"sync"
)

var (
	remoteLoadCmdFlagsInit sync.Once
)

var cliPutCmd = &cobra.Command{
	Use:   "put [config file]",
	Short: "Remote load data into greenplum",
	Args: func(cmd *cobra.Command, args []string) error {
		if len(args) == 0 {
			return errLackOfConfigFile
		}
		return nil
	},

	Run: func(cmd *cobra.Command, args []string) {
		initDefaultGpsscliLogger()

		//parse config
		conf, err := dataapiutil.GetConfig(args[0])
		if err != nil {
			cmdcommon.CheckErrAndLogExit(err, "Fail to get config for dataapi")
		}

		// GRPC Authentication
		auth := &dataapiutil.Authentication{
			Username: cliUserName,
			Password: cliPassword,
		}

		//connect request
		var gpsscli api.GpssClient
		if cliUserName != "" && cliPassword != "" {
			gpsscli, err = dataapiutil.NewClient(conf, auth)
		} else {
			gpsscli, err = dataapiutil.NewClient(conf, nil)
		}
		if err != nil {
			cmdcommon.CheckErrAndLogExit(err, "Fail to new gpsscli client")
		}

		session, err := dataapiutil.ConnectGpss(conf, gpsscli)
		if err != nil {
			cmdcommon.CheckErrAndLogExit(err, "Fail to connect to gpss server")
		}

		//open request
		err = dataapiutil.Open(gpsscli, session, conf.WriteParam, dataapiutil.InsertOperation)
		if err != nil {
			cmdcommon.CheckErrAndLogExit(err, "Fail to send open request to dataapi server")
		}

		//split file into small chunks
		file, err := os.Open(conf.WriteParam.SplitFileOption.FilePath)
		if err != nil {
			msg := fmt.Sprintf("Couldn't open file %s : %v",
				conf.WriteParam.SplitFileOption.FilePath, err)
			cmdcommon.CheckErrAndLogExit(err, msg)
		}
		defer file.Close()

		var splitResult []byte
		splitter := dataapiutil.NewSplitter()
		splitter.FileChunkSize = int64(conf.WriteParam.SplitFileOption.FileChunkSize)
		splitter.SplitFormatter = conf.WriteParam.Format
		splitter.InputFilePath = conf.WriteParam.SplitFileOption.FilePath
		splitter.BulkBuffer = bytes.NewBuffer(make([]byte, 0, splitter.FileChunkSize))

		for {
			splitResult, err = splitter.Split(file)
			if err != nil {
				cmdcommon.CheckErrAndLogExit(err, "Fail to split file for dataapi")
			}

			if splitResult == nil {
				break
			}

			var data []*api.RowData
			if splitter.SplitFormatter.FormatType == "CSV" {
				data = append(data, &api.RowData{Data: splitResult})
			} else if splitter.SplitFormatter.FormatType == "DELIMITED" {
				for _, row := range strings.Split(string(splitResult), "\n") {
					if row != "" {
						data = append(data, &api.RowData{Data: []byte(row)})
					}
				}
			}

			_, err = gpsscli.Write(context.Background(),
				&api.WriteRequest{
					Session: session,
					Rows:    data,
				})
			if err != nil {
				cmdcommon.CheckErrAndLogExit(err, "Fail to send write request to dataapi server")
			}

		}

		//close request
		_, err = dataapiutil.Close(gpsscli, session)
		if err != nil {
			cmdcommon.CheckErrAndLogExit(err, "Fail to send close request to dataapi server")
		}
	},
}

func init() {
	gpsscliCmd.AddCommand(cliPutCmd)
	initRemoteLoadCmdFlags()
}

func initRemoteLoadCmdFlags() {
	remoteLoadCmdFlagsInit.Do(func() {
	})
}
