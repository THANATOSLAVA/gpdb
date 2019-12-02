package fileconfig_test

import (
	"testing"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
)

func TestFileconfig(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Fileconfig Suite")
}

var _ = BeforeSuite(func() {
	gplog.InitializeLogging("gpkafkaload", "")
})
