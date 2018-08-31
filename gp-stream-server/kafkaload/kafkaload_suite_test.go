package kafkaload

import (
	"testing"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
)

var T *testing.T

func TestKafkaload(t *testing.T) {
	T = t
	RegisterFailHandler(Fail)
	RunSpecs(t, "Kafkaload Suite")
}

var _ = BeforeSuite(func() {
	gplog.InitializeLogging("gpkafkaload", "")
})
