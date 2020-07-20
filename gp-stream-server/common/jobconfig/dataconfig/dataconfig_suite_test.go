package dataconfig_test

import (
	"testing"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
)

func TestDataconfig(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Dataconfig Suite")
}
