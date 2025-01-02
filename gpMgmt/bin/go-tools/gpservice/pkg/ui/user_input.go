package ui

import (
	"bufio"
	"fmt"
	"os"
	"strings"
	"time"

	"github.gwd.broadcom.net/TNZ/gp-common-go-libs/gplog"

	"github.com/greenplum-db/gpdb/gpservice/constants"
)

func AskUserYesOrNo(prompt string) bool {
	fmt.Println()
	input := make(chan string, 1)
	reader := bufio.NewReader(os.Stdin)

	for {
		fmt.Printf("%s  Yy|Nn: ", prompt)
		go func() {
			result, err := reader.ReadString('\n')
			if err != nil {
				fmt.Printf("Failed to read input: %v, defaulting to no\n", err)
				result = "n"
			}

			input <- strings.ToLower(strings.TrimSpace(result))
		}()

		select {
		case in := <-input:
			switch in {
			case "y":
				gplog.Verbose("Got user input as yes")
				return true
			case "n":
				gplog.Verbose("Got user input as no")
				return false
			default:
				fmt.Printf("invalid input %q\n", in)
				continue
			}
		case <-time.After(constants.UserInputWaitDurtion * time.Second):
			fmt.Println("\ntimed out, defaulting to no")
			return false
		}

	}
}
