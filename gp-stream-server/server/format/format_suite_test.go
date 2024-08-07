package format_test

import (
	"testing"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/services"
)

func TestFormat(t *testing.T) {
	// logger for format unit test
	l, _ := services.NewLogger(&services.LoggerOption{ProgramName: gpss.ProgramNameFormatTest, Dir: "./"})
	gpss.InitGlobalLogger(l)
	RegisterFailHandler(Fail)
	RunSpecs(t, "Format Suite")
}
