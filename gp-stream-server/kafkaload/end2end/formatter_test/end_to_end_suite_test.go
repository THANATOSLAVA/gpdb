package end2end

import (
	"testing"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	. "github.com/pivotal/gp-stream-server/kafkaload/end2end/test_utils"
)

func TestEndToEnd(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Formater Suite")
}

var _ = BeforeSuite(func() {
	ProjectPath = "../../.."
	SetUpWithGpss("kafka_cov_e2e_formatter")
})

var _ = AfterSuite(func() {
	Clean()
})
