package rabbitmqconfig

import (
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
)

var _ = Describe("config test v2", func() {
	It("stream, CSV allowed", func() {
		data := readConfig("config_test_rabbitmq_mvp_stream_test_config.yml")
		config, err := ParseConfig(data)
		Expect(err).To(BeNil())
		Expect(config.DBConnection.Database).To(Equal("testdb"))
		Expect(config.DBConnection.User).To(Equal("gpadmin"))
		Expect(config.DBConnection.Password).To(Equal("password"))
		Expect(config.DBConnection.Host).To(Equal("localhost"))
		Expect(config.DBConnection.Port).To(Equal(15432))
		Expect(config.Source.Server).To(Equal("gpdmin:password@localhost:5552"))
		Expect(config.Source.Stream).To(Equal("test"))
		_, ok := config.Input.Data.(*shared.CSVSourceDataFormat)
		Expect(ok).To(BeTrue())
		Expect(config.Input.Data.GetColumns()).To(Equal([]shared.Column{{Name: "c1", Type: "int"}, {Name: "c2", Type: "int"}}))
		Expect(config.Input.Encoding).To(Equal("UTF8"))
		Expect(config.Input.ErrorLimit).To(Equal(shared.ErrorLimit("25")))
		Expect(config.GetRabbitmqOutputTable()).To(Equal("tbl_int_text_column"))
		Expect(config.Commit.MaxRow).To(Equal(int64(1000)))
		Expect(config.Commit.Interval).To(Equal(int64(200)))
		Expect(config.Commit.Consistency).To(Equal(shared.ConsistencyAtLeast))

		//Use default value
		Expect(config.Output.Schema).To(Equal("public"))
		Expect(config.Metadata.Schema).To(Equal("staging_schema"))
		//check batch task
		Expect(config.Task.BatchSQL).To(Equal(""))
		Expect(config.Task.BatchInterval).To(Equal(uint64(0)))

		//check schedule default config
		Expect(config.Schedule.MaxRetries).To(Equal(0))
		Expect(config.Schedule.RetryInterval).To(Equal(""))

		Expect(config.Alert.Command).To(Equal("/tmp/alert.sh"))
		Expect(config.Alert.Workdir).To(Equal("/home/gpadmin/"))
	})

	It("queue, CSV allowed", func() {
		data := readConfig("config_test_rabbitmq_mvp_queue_test_config.yml")
		config, err := ParseConfig(data)
		Expect(err).To(BeNil())
		Expect(config.DBConnection.Database).To(Equal("testdb"))
		Expect(config.DBConnection.User).To(Equal("gpadmin"))
		Expect(config.DBConnection.Password).To(Equal("password"))
		Expect(config.DBConnection.Host).To(Equal("localhost"))
		Expect(config.DBConnection.Port).To(Equal(15432))
		Expect(config.Source.Server).To(Equal("gpdmin:password@localhost:5552"))
		Expect(config.Source.Queue).To(Equal("test"))
		_, ok := config.Input.Data.(*shared.CSVSourceDataFormat)
		Expect(ok).To(BeTrue())
		Expect(config.Input.Data.GetColumns()).To(Equal([]shared.Column{{Name: "c1", Type: "int"}, {Name: "c2", Type: "int"}}))
		Expect(config.Input.ErrorLimit).To(Equal(shared.ErrorLimit("25")))
		Expect(config.GetRabbitmqOutputTable()).To(Equal("tbl_int_text_column"))
		Expect(config.Commit.MaxRow).To(Equal(int64(1000)))
		Expect(config.Commit.Interval).To(Equal(int64(200)))
		Expect(config.Commit.Consistency).To(Equal(shared.ConsistencyAtMost))

		//Use default value
		Expect(config.Output.Schema).To(Equal("public"))
		Expect(len(config.Output.Mapping)).To(Equal(2))
		Expect(config.Metadata.Schema).To(Equal("staging_schema"))
		//check batch task
		Expect(config.Task.BatchSQL).To(Equal(""))
		Expect(config.Task.BatchInterval).To(Equal(uint64(0)))

		//check schedule default config
		Expect(config.Schedule.MaxRetries).To(Equal(0))
		Expect(config.Schedule.RetryInterval).To(Equal(""))

		Expect(config.Alert.Command).To(Equal("/tmp/alert.sh"))
		Expect(config.Alert.Workdir).To(Equal("/home/gpadmin/"))
	})

	It("poll options", func() {
		data := readConfig("config_test_rabbitmq_v2_with_poll_options.yml")
		config, err := ParseConfig(data)
		Expect(err).To(BeNil())
		Expect(config.Poll.Timeout).To(Equal(int64(101)))
		Expect(config.Poll.BatchSize).To(Equal(51))
	})

})
