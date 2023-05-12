package services

import (
	"fmt"
	"os"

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
			IncludeFields:   true,
		})
		logger := log.WithFields(logrus.Fields{
			"jobId": "job1",
		})

		pid := os.Getpid()

		logger.Debug("test1")
		fmt.Println(string(buffer.Contents()))
		Expect(string(buffer.Contents())).Should(ContainSubstring(fmt.Sprintf("\u001B[36mjob1 \u001B[0m%d \u001B[32m[DEBUG]\u001B[0m: test1", pid)))
	})
})
