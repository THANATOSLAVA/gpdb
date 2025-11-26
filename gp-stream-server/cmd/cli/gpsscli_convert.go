package cli

import (
	"context"
	"errors"
	"fmt"
	cmdcommon "github.com/pivotal/gp-stream-server/cmd/common"
	"io"
	"os"

	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/parse"
	"github.com/pivotal/gp-stream-server/utils/util"
	"github.com/spf13/cobra"
)

// messages
const (
	ConvertSuccessMsg = "convert file in place successfully"
)

var (
	errInvalidArgument = errors.New("invalid argument")
	editInPlace        bool
)

// convertCmd represents the convert command
var convertCmd = &cobra.Command{
	Use:   "convert <file.yaml | /path/file.yaml>",
	Short: "converts V1/V2 style config yaml file to new style yaml file",
	Long: `when submitting a job, gpss has V1/V2 style config file,
but these config files' structure is different from the gpss open proto file.
So we provide a tool to help customers convert V1/V2 config file to new style
config file whose structure is the same as the open proto.
if flage --edit-in-place(-i) is set, the origin file will be replaced`,
	Args: func(cmd *cobra.Command, args []string) error {
		if len(args) == 0 {
			return errInvalidArgument
		}
		return nil
	},
	Run: func(cmd *cobra.Command, args []string) {
		// for cli convert, we only output the new content defaultly.
		// so, config log level of error for cli convent frontend.
		initGpsscliLogger("", gpss.LogLevelError)
		ctx := context.Background()
		file := args[0]

		content, err := convertYamlToV3(ctx, file, editInPlace)
		if nil != err {
			gpss.Glogger.Errorf("convert pattern failed: %v\n", err)
			return
		}
		if editInPlace {
			gpss.Glogger.Info(ConvertSuccessMsg)
			return
		}
		fmt.Printf("%s\n", content)
	},
}

func init() {
	gpsscliCmd.AddCommand(convertCmd)
	convertCmd.PersistentFlags().BoolVarP(&editInPlace, cmdcommon.FlagNameEditInPlace.String(), "i", false, "convert the file in place")
}

func convertYamlToV3(ctx context.Context, filename string, editInPlace bool) (replacement []byte, err error) {
	defer func() { err = util.ErrWrap(err, "singleConvert failed") }()
	f, err := os.OpenFile(filename, os.O_RDWR, 0644)
	if err != nil {
		return
	}

	defer f.Close()
	content, err := io.ReadAll(f)
	if err != nil {
		return
	}
	replacement, err = parse.ConfigConvert(content)
	if !editInPlace || err != nil {
		return
	}
	if err = f.Truncate(0); err != nil {
		return
	}
	if _, err = f.Seek(0, 0); err != nil {
		return
	}
	_, err = f.Write(replacement)
	return
}
