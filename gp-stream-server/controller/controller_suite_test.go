package controller

import (
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"

	"testing"
)

var T *testing.T = nil

func TestController(t *testing.T) {
	T = t
	RegisterFailHandler(Fail)
	RunSpecs(t, "Controller Suite")
}
