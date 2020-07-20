package fileconfig_test

import (
	"testing"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
)

func TestFileconfig(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Fileconfig Suite")
}
