package cli_test

import (
	"bytes"
	"context"
	"syscall"
	"time"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"

	"github.com/pivotal/gp-stream-server/cmd/e2e/testutil"
)

var _ = Describe("gpss command option behavior test", func() {
	It("gpss --config option warning", func() {
		gpssOptions := testutil.WithGpssArgsPrefix(
			testutil.WithArgument(testutil.EmptyFlag(),
				testutil.GetTestDataPath("gpss_5001.json")),
		)

		cmd, output, err := testutil.StartGpssServerWithPath(
			context.Background(),
			testutil.GpssProgramForTest,
			gpssOptions, true)
		Expect(err).NotTo(HaveOccurred())
		var buffer bytes.Buffer
		go func() {
			for m := range output {
				buffer.WriteString(m)
			}
		}()
		time.Sleep(1 * time.Second)

		_ = cmd.Process.Signal(syscall.SIGUSR1)
		_, _ = cmd.Process.Wait()

		Expect(buffer.String()).Should(ContainSubstring("this command line format would be deprecated soon. please use 'gpss -c gpss.json' instead"))
	})
})
