package cli

import (
	"bufio"
	"context"
	"fmt"
	cmdcommon "github.com/pivotal/gp-stream-server/cmd/common"
	"os"
	"strings"

	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/common"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	"github.com/pivotal/gp-stream-server/services"
	"github.com/spf13/cobra"
)

const (
	tipsToInputPassword = "please input your password"
)

// shadowCmd represents the shadow command
var shadowCmd = &cobra.Command{
	Use:   "shadow",
	Short: "shadow your password using the shadow key in config or a default key",
	Long: `shadow command shadows your password using the key in config.json
or a default key which is hadden.
Using AES256 and the CBC mode to encrypt and decrypt.`,
	Run: func(cmd *cobra.Command, args []string) {
		config, err := common.GetConfig(cliConfig)
		cmdcommon.CheckErrAndLogExit(err, "cli config file is invalid")
		initDefaultGpsscliLogger()
		password := getPassword()
		intelligencer, err := services.NewIntelligencer()
		cmdcommon.CheckErrAndLogExit(err, "fail to new intelligence service")

		var ctx = context.Background()
		key := config.GetShadowKey()
		kt := gpss.NewKeyText(key, password)
		hash, err := intelligencer.Encrypt(ctx, kt)

		cmdcommon.CheckErrAndLogExit(err, "fail to Shadow")
		fmt.Println(`"` + shared.KeywordShadow + hash + `"`)
	},
}

func getPassword() string {
	fmt.Println(tipsToInputPassword)
	var password string
	in := bufio.NewReader(os.Stdin)
	password, err := in.ReadString('\n')
	cmdcommon.CheckErrAndLogExit(err, "fail to input password")
	password = strings.TrimSuffix(password, "\n")
	return password
}

func init() {
	gpsscliCmd.AddCommand(shadowCmd)
}
