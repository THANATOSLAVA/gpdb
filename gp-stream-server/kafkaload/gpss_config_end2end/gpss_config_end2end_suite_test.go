package end2end_test

import (
	"testing"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
)

func TestGpssConfigEnd2end(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "GpssConfigEnd2end Suite")
}

var gpssPath = "../../gpss"

var _ = BeforeSuite(func() {
	gplog.InitializeLogging("gpss_end2end", "./")
})
