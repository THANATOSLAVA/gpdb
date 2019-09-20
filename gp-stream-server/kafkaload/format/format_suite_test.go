package format_test

import (
	"testing"

	"github.com/greenplum-db/gp-common-go-libs/gplog"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
)

func TestFormat(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Format Suite")
}

var _ = BeforeSuite(func() {
	gplog.InitializeLogging("gpkafkaload", "")
})
