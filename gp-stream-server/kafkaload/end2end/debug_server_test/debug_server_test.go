package end2end

import (
	"net/http"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	utils "github.com/pivotal/gp-stream-server/kafkaload/end2end/test_utils"
)

var _ = Describe("DebugServer", func() {
	It("gpss should listen to debug port, if there is a debug port config in gpss.json", func() {
		gpssConfig := "gpfdist_8090_with_debug_port.json"
		gpssConfigPath := utils.GetConfigPath(gpssConfig)
		utils.StartGpssWithoutDebugPortCliOption(CovFile, gpssConfigPath)

		resp, err := http.Get("http://127.0.0.1:9998/debug/pprof/")
		Expect(err).To(BeNil())
		defer resp.Body.Close()
		Expect(resp.StatusCode).To(Equal(200))
	})
})
