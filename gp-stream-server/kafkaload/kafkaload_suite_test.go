package kafkaload

import (
	"testing"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
)

var T *testing.T

func TestKafkaload(t *testing.T) {
	T = t
	RegisterFailHandler(Fail)
	RunSpecs(t, "Kafkaload Suite")
}
