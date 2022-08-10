package jobconfig_test

import (
	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/services"
	"testing"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
)

func TestJobconfig(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Jobconfig Suite")
}

var _ = BeforeSuite(func() {
	l, _ := services.NewLogger(&services.LoggerOption{ProgramName: gpss.ProgramNameGpssConfigTest, Dir: "./"})
	gpss.InitGlobalLogger(l)
})
