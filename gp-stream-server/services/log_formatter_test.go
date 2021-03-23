package services

import (
	"fmt"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/onsi/gomega/gbytes"
	"github.com/sirupsen/logrus"
)

var _ = Describe("Test prettyFormatter", func() {
	It("Test log date time format", func() {
		buffer := gbytes.NewBuffer()
		log := logrus.New()
		log.SetLevel(logrus.DebugLevel)
		log.SetOutput(buffer)
		log.SetFormatter(&prettyFormatter{
			TimestampFormat: "2006-01-02",
			EnableColor:     true,
		})
		logger := log.WithFields(logrus.Fields{
			"name":      "job1",
			"component": "c1",
		})

		logger.Debug("test1")
		fmt.Println(string(buffer.Contents()))
		Expect(string(buffer.Contents())).Should(ContainSubstring("\x1b[36m[component:c1][name:job1]\x1b[0m\x1b[32m[DEBUG]\x1b[0m: test1"))
	})
})
