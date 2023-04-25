package rabbitmqload

import (
	"errors"
	"fmt"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/common/jobconfig/rabbitmqconfig"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	"github.com/pivotal/gp-stream-server/server/format"
	"strconv"
	"time"
)

var _ = Describe("common test", func() {
	It("test parse uris", func() {
		cases := []struct {
			template string
			server   string
			vhost    string
			expected []string
		}{
			{streamUriTemplate, "gpss:gpss@192.168.1.2:5672", "", []string{
				"rabbitmq-stream://gpss:gpss@192.168.1.2:5672/",
			}},
			{streamUriTemplate, "gpss:gpss@192.168.1.2:5672", "/", []string{
				"rabbitmq-stream://gpss:gpss@192.168.1.2:5672/",
			}},
			{streamUriTemplate, "gpss:gpss@192.168.1.2:5672,gp:gp@192.168.1.3:5673", "", []string{
				"rabbitmq-stream://gpss:gpss@192.168.1.2:5672/",
				"rabbitmq-stream://gp:gp@192.168.1.3:5673/",
			}},
			{streamUriTemplate, "gpss:gpss@192.168.1.2:5672,gp:gp@192.168.1.3:5673", "dev", []string{
				"rabbitmq-stream://gpss:gpss@192.168.1.2:5672/dev",
				"rabbitmq-stream://gp:gp@192.168.1.3:5673/dev",
			}},
			{amqpUriTemplate, "gpss:gpss@192.168.1.2:5672", "", []string{
				"amqp://gpss:gpss@192.168.1.2:5672/",
			}},
			{amqpUriTemplate, "gpss:gpss@192.168.1.2:5672", "/", []string{
				"amqp://gpss:gpss@192.168.1.2:5672/",
			}},
			{amqpUriTemplate, "gpss:gpss@192.168.1.2:5672,gp:gp@192.168.1.3:5673", "", []string{
				"amqp://gpss:gpss@192.168.1.2:5672/",
				"amqp://gp:gp@192.168.1.3:5673/",
			}},
			{amqpUriTemplate, "gpss:gpss@192.168.1.2:5672,gp:gp@192.168.1.3:5673", "dev", []string{
				"amqp://gpss:gpss@192.168.1.2:5672/dev",
				"amqp://gp:gp@192.168.1.3:5673/dev",
			}},
		}

		job := &RabbitMQBaseJob{}
		for _, c := range cases {
			v := job.parseUris(c.template, c.server, c.vhost)
			Expect(len(v) == len(c.expected)).To(BeTrue())
			for i := 0; i < len(v); i++ {
				Expect(v[i]).To(Equal(c.expected[i]))
			}
		}
	})
	It("test parse bool property", func() {
		cases := []struct {
			key         string
			value       string
			expected    bool
			expectedErr error
		}{
			{"testKey", "true", true, nil},
			{"testKey", "TRUE", true, nil},
			{"testKey", "True", true, nil},
			{"testKey", "false", false, nil},
			{"testKey", "FALSE", false, nil},
			{"testKey", "False", false, nil},
			{"testKey", "0", false, nil},
			{"testKey", "1", true, nil},
			{"testKey", "t1rue", false, strconv.ErrSyntax},
			{"testKey", "falxxse", false, strconv.ErrSyntax},
		}

		job := &RabbitMQBaseJob{}
		for _, c := range cases {
			v, err := job.parseBoolProperty(c.key, c.value)
			if c.expectedErr != nil {
				Expect(errors.Is(err, c.expectedErr)).To(BeTrue())
			} else {
				Expect(err).To(BeNil())
				Expect(v == c.expected).To(BeTrue())
			}
		}
	})

	It("test parse int property", func() {
		cases := []struct {
			key         string
			value       string
			expected    int
			expectedErr error
		}{
			{"testKey", "0", 0, nil},
			{"testKey", "1", 1, nil},
			{"testKey", "-1", -1, nil},
			{"testKey", "a", 0, strconv.ErrSyntax},
		}

		job := &RabbitMQBaseJob{}
		for _, c := range cases {
			v, err := job.parseIntProperty(c.key, c.value)
			if c.expectedErr != nil {
				Expect(errors.Is(err, c.expectedErr)).To(BeTrue())
			} else {
				Expect(err).To(BeNil())
				Expect(v == c.expected).To(BeTrue())
			}
		}
	})

	It("test parse quit-at-eof-after string", func() {
		_, offset := time.Now().Zone()
		offset *= 1000
		fmt.Println("zone offset:", offset)
		//l := time.Local
		cases := []struct {
			quitAtEofAfter string
			now            string
			expected       int64
			expectedErr    bool
		}{
			{"00:00:00", "2020-01-02 11:12:13", int64(1577923200000 - offset), false},
			{"00:00:01", "2020-01-02 11:12:13", int64(1577923201000 - offset), false},
			{"13:14:15", "2020-01-02 11:12:13", int64(1577970855000 - offset), false},
			{"00:00:0x", "2020-01-02 11:12:13", 0, true},
			{"25:00:01", "2020-01-02 11:12:13", 0, true},
		}
		job := &RabbitMQBaseJob{}
		for _, c := range cases {
			timeNow = func() time.Time {
				now, _ := time.ParseInLocation("2006-01-02 15:04:05", c.now, time.Local)
				return now
			}
			v, err := job.parseTimestampByQuitAtEOFAfter(c.quitAtEofAfter)
			if c.expectedErr {
				// parse error
				Expect(err).NotTo(BeNil())
			} else {
				Expect(err).To(BeNil())
				Expect(v).To(Equal(c.expected))
			}
		}
	})

	It("base rabbitmq job", func() {
		properties := make(map[string]string)
		connection := shared.GreenplumConnection{
			Database: "testdb",
			User:     "gpss",
			Password: "gpsspass",
		}
		task := rabbitmqconfig.ConfigTask{
			PrepareSQL:    "prepare",
			TeardownSQL:   "teardown",
			BatchSQL:      "batch",
			BatchInterval: 1,
		}
		commit := rabbitmqconfig.ConfigRabbitmqCommit{
			MaxRow:   100,
			Interval: 500,
		}
		jobConfig := &rabbitmqconfig.Config{
			DBConnection: connection,
			Properties:   properties,
			Task:         task,
			Commit:       commit,
		}
		job := &RabbitMQBaseJob{
			jobConfig: jobConfig,
		}
		Expect(job.GetDatabaseConnectionConfig()).To(Equal(connection))

		_, err := job.InitOffsetHistoryStore(nil)
		Expect(err).To(BeNil())

		columns := []shared.Column{
			{
				Name: "id",
				Type: "text",
			},
			{
				Name: "name",
				Type: "text",
			},
		}
		configInputOptions := &shared.ConfigInputOption{
			Format:  "CSV",
			Columns: columns,
		}
		data, err := shared.NewSourceDataFormatterFromConfigInputOption(configInputOptions)
		Expect(err).To(BeNil())
		jobConfig.Input.Data = data
		container, err := job.InitFormatContainer()
		Expect(err).To(BeNil())
		Expect(container).NotTo(BeNil())
		Expect(container.GetColumns()).To(Equal(columns))
		_, ok := container.(*format.SingleFormatContainer)
		Expect(ok).To(BeTrue())

		configInputOptions = &shared.ConfigInputOption{Format: "JSON"}
		meta, err := shared.NewSourceDataFormatterFromConfigInputOption(configInputOptions)
		Expect(err).To(BeNil())
		jobConfig.Input.Meta = meta
		container, err = job.InitFormatContainer()
		Expect(err).To(BeNil())
		Expect(container).NotTo(BeNil())
		_, ok = container.(*format.MultiFormatContainer)
		Expect(ok).To(BeTrue())

		jobConfig.Input.Meta = nil
		configInputOptions = &shared.ConfigInputOption{Format: "CUSTOM", Columns: columns}
		data, err = shared.NewSourceDataFormatterFromConfigInputOption(configInputOptions)
		Expect(err).To(BeNil())
		jobConfig.Input.Data = data
		container, err = job.InitFormatContainer()
		Expect(err).To(BeNil())
		Expect(container).NotTo(BeNil())
		_, ok = container.(*format.MultiFormatContainer)
		Expect(ok).To(BeTrue())

		Expect(job.getEofWhenIdle()).To(Equal(int64(defaultEofWhenIdle)))
		properties[eofWhenIdlePropertyName] = "30000"
		Expect(job.getEofWhenIdle()).To(Equal(int64(30000)))

		Expect(job.getConsumerName("test")).To(Equal("gpss_rabbitmq_consumer_test"))
		properties[consumerNamePropertyName] = "gpss"
		Expect(job.getConsumerName("test")).To(Equal("gpss"))

		Expect(job.GetPrepareTeardownTaskOptions()).To(Equal(task))
		Expect(job.GetExternalTablePrefix()).To(Equal(externalTablePrefix))
		Expect(job.GetConfigKey()).To(Equal(jobConfig.GetConfigKey()))
		Expect(job.GetBatchCommitOptions()).To(Equal(commit))
		Expect(job.GetConfigCommonContainer()).To(Equal(jobConfig))

	})
})
