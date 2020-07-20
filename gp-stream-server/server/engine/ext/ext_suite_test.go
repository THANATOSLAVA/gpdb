package ext_test

import (
	"testing"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/services"
)

var T *testing.T

func TestExt(t *testing.T) {
	T = t
	RegisterFailHandler(Fail)
	RunSpecs(t, "Ext Suite")
}

var _ = BeforeSuite(func() {
	l, _ := services.NewLogger(&services.LoggerOption{ProgramName: gpss.ProgramNameEngineTest, Dir: "./"})
	gpss.InitGlobalLogger(l)
})
