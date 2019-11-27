package end2end_test

import (
	"fmt"
	"os"
	"os/exec"
	"syscall"
	"time"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/greenplum-db/gp-common-go-libs/operating"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
)

var _ = Describe("gpss log dir tests", func() {
	var gpssLogDir = "/tmp/gpss/"

	Describe("gpss log to /tmp/gpss dir", func() {
		var gpssProcess *os.Process
		BeforeEach(func() {
			err := os.RemoveAll(gpssLogDir)
			Expect(err).Should(BeNil())
			err = os.MkdirAll(gpssLogDir, 0755)
			Expect(err).Should(BeNil())
		})
		AfterEach(func() {
			if gpssProcess != nil {
				gpssProcess.Kill()
			}
		})

		It("gpss run with -l /tmp/gpss/", func() {
			// FIXME(use testdata in cmd/e2e)
			cmd := exec.Command(gpssPath, "-l", gpssLogDir)
			if err := cmd.Start(); err != nil {
				Fail(fmt.Sprintf("Could not run gpss: %v", err))
			}
			for i := 0; i < 3; i++ {
				time.Sleep(time.Second)
				gpssProcess = cmd.Process
				timestamp := operating.System.Now().Format("20060102")
				filename := fmt.Sprintf("%sgpss_%s.log", gpssLogDir, timestamp)
				_, err := os.Stat(filename)
				if err == nil {
					return
				}
				if os.IsNotExist(err) {
					continue
				}
				if err != nil {
					gplog.Debug("%s not exits %v", filename, err)
				}
				Fail("Error: " + err.Error())
			}
			Fail("Failed after 3 times of retry")
		})

		// TODO move to cmd/e2e
		It("gpss run with -l /tmp/gpss/, then rotate log file", func() {
			cmd := exec.Command(gpssPath, "-l", gpssLogDir)
			if err := cmd.Start(); err != nil {
				Fail(fmt.Sprintf("Could not run gpss: %v", err))
			}
			gpssProcess = cmd.Process
			timestamp := operating.System.Now().Format("20060102")
			filename := fmt.Sprintf("%sgpss_%s.log", gpssLogDir, timestamp)
			for j := 0; j < 3; j++ {
				for i := 0; i < 3; i++ {
					time.Sleep(time.Second)
					_, err := os.Stat(filename)
					if err == nil {
						cmd = exec.Command("bash", "-c", "mv /tmp/gpss/gpss_20* /tmp/gpss/gpss_old.log")
						if err := cmd.Run(); err != nil {
							Fail(fmt.Sprintf("Could not mv gpss log: %v", err))
						}
						break
					}
					if os.IsNotExist(err) {
						continue
					}
				}
				i := 0
				gpssProcess.Signal(syscall.SIGUSR2)
				for ; i < 3; i++ {
					time.Sleep(time.Second)
					_, err := os.Stat(filename)
					if err == nil {
						break
					}
					if os.IsNotExist(err) {
						continue
					}
					if err != nil {
						gplog.Debug("%s not exits %v", filename, err)
					}
					Fail("Error: " + err.Error())
				}
				if i >= 3 {
					Fail("Failed after 3 times of retry")
				}
			}
		})
	})

})
