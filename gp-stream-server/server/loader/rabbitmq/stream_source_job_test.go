package rabbitmqload

import (
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/common/jobconfig/rabbitmqconfig"
	"github.com/rabbitmq/rabbitmq-stream-go-client/pkg/stream"
)

var _ = Describe("stream job test", func() {
	It("test apply properties", func() {
		cases := []struct {
			properties map[string]string
			expected   struct {
				tcpNoDelay     bool
				tcpReadBuffer  int
				tcpWriteBuffer int
			}
			expectedErr bool
		}{
			{
				properties: map[string]string{
					tcpNoDelayPropertyName:     "true",
					tcpReadBufferPropertyName:  "10",
					tcpWriteBufferPropertyName: "20",
				},
				expected: struct {
					tcpNoDelay     bool
					tcpReadBuffer  int
					tcpWriteBuffer int
				}{
					tcpNoDelay:     true,
					tcpReadBuffer:  10,
					tcpWriteBuffer: 20,
				},
				expectedErr: false,
			},
			{
				properties: map[string]string{
					tcpNoDelayPropertyName:     "false",
					tcpReadBufferPropertyName:  "10",
					tcpWriteBufferPropertyName: "20",
				},
				expected: struct {
					tcpNoDelay     bool
					tcpReadBuffer  int
					tcpWriteBuffer int
				}{
					tcpNoDelay:     false,
					tcpReadBuffer:  10,
					tcpWriteBuffer: 20,
				},
				expectedErr: false,
			},
			{
				properties: map[string]string{
					tcpNoDelayPropertyName:     "false_1",
					tcpReadBufferPropertyName:  "10",
					tcpWriteBufferPropertyName: "20",
				},
				expected: struct {
					tcpNoDelay     bool
					tcpReadBuffer  int
					tcpWriteBuffer int
				}{},
				expectedErr: true,
			},
			{
				properties: map[string]string{
					tcpNoDelayPropertyName:     "false",
					tcpReadBufferPropertyName:  "10x",
					tcpWriteBufferPropertyName: "20",
				},
				expected: struct {
					tcpNoDelay     bool
					tcpReadBuffer  int
					tcpWriteBuffer int
				}{},
				expectedErr: true,
			},
			{
				properties: map[string]string{
					tcpNoDelayPropertyName:     "false",
					tcpReadBufferPropertyName:  "10",
					tcpWriteBufferPropertyName: "20x",
				},
				expected: struct {
					tcpNoDelay     bool
					tcpReadBuffer  int
					tcpWriteBuffer int
				}{},
				expectedErr: true,
			},
		}
		for _, c := range cases {
			jobConfig := &rabbitmqconfig.ForeignSourceJobConfig{
				Properties: c.properties,
			}
			j := &StreamJob{
				RabbitMQBaseJob: RabbitMQBaseJob{
					jobConfig: jobConfig,
				},
			}
			options := stream.NewEnvironmentOptions()
			err := j.applyProperties(options)
			if c.expectedErr {
				Expect(err).NotTo(BeNil())
			} else {
				Expect(options.TCPParameters.NoDelay).To(Equal(c.expected.tcpNoDelay))
				Expect(options.TCPParameters.ReadBuffer).To(Equal(c.expected.tcpReadBuffer))
				Expect(options.TCPParameters.WriteBuffer).To(Equal(c.expected.tcpWriteBuffer))
			}
		}
	})
})
