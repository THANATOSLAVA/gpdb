package program

import (
	"fmt"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/greenplum-db/gpdb/gpservice/constants"
	"github.com/greenplum-db/gpdb/gpservice/pkg/ui"
	"github.gwd.broadcom.net/TNZ/gp-common-go-libs/gplog"
)

var (
	terminationRequested bool
	SigtermReceived      bool
	ch                   = make(chan os.Signal, 1)
	mu                   sync.RWMutex
)

// Specific type of error for interrupt
type ErrorUserTermination struct{}

func (*ErrorUserTermination) Error() string {
	return "program was terminated by the user"
}

func SetSignalHandler(ctrl *ui.StreamController, cleanup func()) {
	signal.Notify(ch, syscall.SIGINT, syscall.SIGTERM)
	signal.Ignore(syscall.SIGHUP)

	go func() {
		for sig := range ch {
			HandleSignal(sig, ctrl)
		}
	}()

	go func() {
		ticker := time.NewTicker(constants.CheckInterruptFrequency)
		defer ticker.Stop()

		for ; true; <-ticker.C {
			if IsTerminationRequested() {
				cleanup()
				return
			}
		}
	}()
}

// HandleSignal handles the given signal and performs the necessary actions based on the signal received.
// If the signal is SIGINT, it pauses the hub stream parsing and prompts the user to continue terminating the current execution.
// If the signal is SIGTERM, it sets the terminationRequested flag to true.
// For any other signal, it logs the signal received.
func HandleSignal(sig os.Signal, ctrl *ui.StreamController) {
	switch sig {
	case syscall.SIGINT:
		signal.Ignore(syscall.SIGINT)
		logMessage := "received an interrupt signal"
		promptText := "Do you want to continue terminating the current execution?"

		if ctrl != nil && ctrl.State() != ui.StreamNotStarted {
			// pause the hub stream parsing so we could display a prompt
			ctrl.SetState(ui.StreamPaused)

			// wait until the stream is paused
			ctrl.WaitUntilPaused()

			// clear the current line to remove the CTRL-C character (^C)
			fmt.Println("\033[F")
			gplog.Warn("%s", logMessage)

			terminate := ui.AskUserYesOrNo(promptText)
			if !terminate {
				signal.Notify(ch, syscall.SIGINT, syscall.SIGTERM)
				// resume the stream
				ctrl.SetState(ui.StreamRunning)
			} else {
				setTerminationRequested()
				ctrl.SetState(ui.StreamDiscard) // discard all the stream responses we get while we waited for the user confirmation
			}
		} else {
			gplog.Warn("%s", logMessage)
			terminate := ui.AskUserYesOrNo(promptText)
			if !terminate {
				signal.Notify(ch, syscall.SIGINT, syscall.SIGTERM)
			} else {
				setTerminationRequested()
			}
		}

	case syscall.SIGTERM:
		gplog.Warn("received a termination signal")
		SigtermReceived = true
		setTerminationRequested()

	default:
		gplog.Debug("signal received: %s\n", sig.String())
	}
}

func IsTerminationRequested() bool {
	mu.RLock()
	defer mu.RUnlock()

	return terminationRequested
}

func setTerminationRequested() {
	mu.Lock()
	defer mu.Unlock()

	terminationRequested = true
}

func ResetTerminationRequested() {
	mu.Lock()
	defer mu.Unlock()

	terminationRequested = false
}
