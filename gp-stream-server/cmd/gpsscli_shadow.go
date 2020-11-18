package cmd

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/pivotal/gp-stream-server/common"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	"github.com/pivotal/gp-stream-server/server/controller"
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
		checkErrAndLogExit(err, "cli config file is invalid")
		initDefaultGpsscliLogger()
		password := getPassword()
		intelligencer, err := services.NewIntelligencer()
		checkErrAndLogExit(err, "fail to new intelligence service")
		ctrl, err := controller.NewServerController(&controller.Options{
			Conf:          config,
			Intelligencer: intelligencer,
			Collector:     services.NewPseudoJobCollector(),
			JobStore:      services.NewPseudoJobStore(),
		})
		checkErrAndLogExit(err, "fail to new controller")
		var ctx = context.Background()
		hash, err := ctrl.Shadow(ctx, password)
		checkErrAndLogExit(err, "fail to Shadow")
		fmt.Println(`"` + shared.KeywordShadow + hash + `"`)
	},
}

func getPassword() string {
	fmt.Println(tipsToInputPassword)
	var password string
	in := bufio.NewReader(os.Stdin)
	password, err := in.ReadString('\n')
	checkErrAndLogExit(err, "fail to input password")
	password = strings.TrimSuffix(password, "\n")
	return password
}

func init() {
	gpsscliCmd.AddCommand(shadowCmd)
}
