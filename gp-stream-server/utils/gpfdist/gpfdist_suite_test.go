package gpfdist_test

import (
	"testing"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/services"
)

var T *testing.T

func TestGpfdist(t *testing.T) {
	T = t
	RegisterFailHandler(Fail)
	RunSpecs(t, "Gpfdist Suite")
}

var _ = BeforeSuite(func() {
	l, _ := services.NewLogger(&services.LoggerOption{ProgramName: gpss.ProgramNameGpfdistTest, Dir: "./"})
	gpss.InitGlobalLogger(l)
})
