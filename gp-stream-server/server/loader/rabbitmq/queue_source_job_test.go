package rabbitmqload

import (
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/common/jobconfig/rabbitmqconfig"
)

var _ = Describe("queue job test", func() {
	It("test get prefetch count", func() {
		cases := []struct {
			properties  map[string]string
			expected    int
			expectedErr bool
		}{
			{map[string]string{prefetchCountPropertyName: "1"}, 1, false},
			{map[string]string{}, 0, false},
			{map[string]string{prefetchCountPropertyName: "x"}, 0, true},
		}
		for _, c := range cases {
			jobConfig := &rabbitmqconfig.ForeignSourceJobConfig{
				Properties: c.properties,
			}
			j := &QueueJob{
				RabbitMQBaseJob: RabbitMQBaseJob{
					jobConfig: jobConfig,
				},
			}
			prefetch, err := j.getPrefetchCount()
			if c.expectedErr {
				Expect(err).NotTo(BeNil())
			} else {
				Expect(prefetch).To(Equal(c.expected))
			}
		}
	})

	It("test warn unsupported properties", func() {
		cases := []struct {
			properties  map[string]string
			expected    bool
			expectedErr bool
		}{
			{map[string]string{"qos.prefetch.count": "1", "consumer.name": "gpss", "eof.when.idle": "10000"}, false, false},
			{map[string]string{"qos.prefetch.count": "1", "consumer.name": "gpss", "eof.when.idle": "10000", "unsupported": "xx"}, true, false},
			{map[string]string{}, false, false},
		}
		for _, c := range cases {
			jobConfig := &rabbitmqconfig.ForeignSourceJobConfig{
				Properties: c.properties,
			}
			j := &QueueJob{
				RabbitMQBaseJob: RabbitMQBaseJob{
					jobConfig: jobConfig,
				},
			}
			warn := j.warnUnSupportedProperties()
			Expect(warn).To(Equal(c.expected))
		}
	})
})
