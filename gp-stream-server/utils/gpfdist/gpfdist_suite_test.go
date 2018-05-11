package gpfdist

import (
	"testing"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
)

var T *testing.T

func TestGpfdist(t *testing.T) {
	T = t
	RegisterFailHandler(Fail)
	RunSpecs(t, "Gpfdist Suite")
}
