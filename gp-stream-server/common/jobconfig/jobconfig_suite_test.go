package jobconfig_test

import (
	"testing"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
)

func TestJobconfig(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Jobconfig Suite")
}

var _ = BeforeSuite(func() {
	gplog.InitializeLogging("gpkafkaload", "")
})
