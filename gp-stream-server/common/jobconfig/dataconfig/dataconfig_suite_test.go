package dataconfig_test

import (
	"testing"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
)

func TestDataconfig(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Dataconfig Suite")
}

var _ = BeforeSuite(func() {
	gplog.InitializeLogging("gpss", "")
})
