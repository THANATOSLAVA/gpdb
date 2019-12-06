package ext_test

import (
	"testing"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
)

var T *testing.T

func TestExt(t *testing.T) {
	T = t
	RegisterFailHandler(Fail)
	RunSpecs(t, "Ext Suite")
}

var _ = BeforeSuite(func() {
	gplog.InitializeLogging("gpkafkaload", "")
})
