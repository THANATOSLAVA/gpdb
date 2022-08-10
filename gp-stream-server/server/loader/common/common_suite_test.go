package common_test

import (
	"testing"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/services"
)

var T *testing.T

func TestLoaderCommon(t *testing.T) {
	T = t
	RegisterFailHandler(Fail)
	RunSpecs(t, "common loader Suite")
}

var _ = BeforeSuite(func() {
	// logger for kafkaload unit test
	l, _ := services.NewLogger(&services.LoggerOption{ProgramName: gpss.ProgramNameKafkaloadTest, Dir: "./"})
	gpss.InitGlobalLogger(l)
})
