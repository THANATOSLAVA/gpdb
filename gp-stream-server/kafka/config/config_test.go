package config

import (
	"testing"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
)

func TestConfig(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "parse yaml config file")
}

var _ = Describe("config test", func() {
	It("parse correct yaml config file", func() {
		configFile := "config.yml"
		config, _ := ParseConfig(configFile)
		Expect(config.Database).To(Equal("test"))
		Expect(config.User).To(Equal("gpadmin"))
		Expect(config.Host).To(Equal("mdw-1"))
		Expect(config.Port).To(Equal(5432))
		Expect(config.Kafka.Input.Source.Brokers).To(Equal("brokerhost1:9092"))
		Expect(config.Kafka.Input.Source.Topic).To(Equal("pro_customer_expense"))
		Expect(config.Kafka.Input.Columns).To(Equal([]Column{{Name: "a"}, {Name: "b"}}))
		Expect(config.Kafka.Input.Format).To(Equal("csv"))
		Expect(config.Kafka.Input.ErrorLimit).To(Equal(25))
		Expect(config.Kafka.Output.Table).To(Equal("payables.expenses"))

	})
	It("config file not exist", func() {
		configFile := "config1.yml"
		_, err := ParseConfig(configFile)
		Expect(err).ShouldNot(BeNil())
	})

})
