package plugin

import (
	"testing"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/services"
)

var T *testing.T

func TestPlugin(t *testing.T) {
	T = t
	RegisterFailHandler(Fail)
	RunSpecs(t, "plugin suite")
}

var _ = BeforeSuite(func() {
	l, _ := services.NewLogger(&services.LoggerOption{ProgramName: gpss.ProgramNamePluginTest, Dir: "./"})
	gpss.InitGlobalLogger(l)
})
