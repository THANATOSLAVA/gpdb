package cmd

import (
	"fmt"
	"os"

	"github.com/pkg/errors"
	"github.com/spf13/cobra"
	"google.golang.org/grpc"
)

const (
	programNameGpsscli = "gpsscli"
)

var (
	gpssHost string
	gpssPort string
)

var (
	errLackOfConfigFile = errors.New("A config file is needed")
	errLackOfJobID      = errors.New("A job ID is needed")
)

// gpsscliCmd represents the gpsscli command
var gpsscliCmd = &cobra.Command{
	Use:   "gpsscli",
	Short: "gpsscli is client command utility for the Greenplum Stream Server.",
	Long: `gpsscli provides subcommands to manage Greenplum Stream Server load jobs
and to view job status, progress, and history.`,
	Version: currentVersion,
}

func initGpsscliLogger() {
	initLogger(programNameGpsscli)
}

func tearDown() {
	if err := recover(); err != nil {
		fmt.Printf("%v\n", err)
		os.Exit(1)
	}
}

// ExecuteGpsscliCmd executes the gpsscli command
func ExecuteGpsscliCmd() {
	defer tearDown()
	gpsscliCmd.Execute()
}

// GetGpsscliCmd returns gpsscli command for doc
func GetGpsscliCmd() *cobra.Command {
	return gpsscliCmd
}

func init() {
	rootCmdFlags := getRootCmdFlags()
	gpsscliCmd.PersistentFlags().AddFlagSet(rootCmdFlags)
	gpsscliCmd.PersistentFlags().StringVar(&gpssHost, "gpss-host", "127.0.0.1", "gpss host address")
	gpsscliCmd.PersistentFlags().StringVar(&gpssPort, "gpss-port", "5000", "gpss host port")
}

func grpcDial(host, port string) (conn *grpc.ClientConn, err error) {
	addr := fmt.Sprintf("%v:%v", host, port)
	return grpc.Dial(addr, grpc.WithInsecure())
}
