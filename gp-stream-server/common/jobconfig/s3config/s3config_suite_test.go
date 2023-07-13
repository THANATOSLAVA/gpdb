package s3config_test

import (
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	"github.com/pivotal/gp-stream-server/parse"
	"io/ioutil"
	"path"
	"testing"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
)

func TestS3config(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "S3config Suite")
}

func readTestConfig(configFile string) []byte {
	fullpath := path.Join("v3config", configFile)
	data, err := ioutil.ReadFile(fullpath)
	if err != nil {
		Fail(err.Error())
	}
	return data
}

const target_ini1 string = `[hello]
version = 1
accessid = 123
secret = 456
token = 789
chunksize = 4096
threadnum = 4
gpcheckcloud_newline = "\n"
autocompress = false
loglevel = debug
logtype = internal
logserverhost = 127.0.0.1
logserverport = 9999
encryption = false
proxy = S5://xxxx
verifycert = false
server_side_encryption = fake
low_speed_limit = 1
low_speed_time = 2
`

var _ = Describe("config test", func() {
	It("parse correct yaml config file", func() {
		data := readTestConfig("config_test_simple_correct.yml")
		config, ok := parse.OmniParseToS3(data)
		Expect(ok).To(BeTrue())
		Expect(config.DBConnection.Database).To(Equal("postgres"))
		Expect(config.DBConnection.User).To(Equal("zhaorui"))
		Expect(config.DBConnection.Password).To(Equal("password"))
		Expect(config.DBConnection.Host).To(Equal("localhost"))
		Expect(config.DBConnection.Port).To(Equal(6000))
		Expect(config.Source.URL).To(Equal("s3://s3-us-east-1.amazonaws.com/us-east-1.s3test.pivotal.io/regress/small17/data0000 config=/home/zhaorui/workspace/6_greenplum/gpdb/gpcloud.conf"))
		_, suc := config.Input.Content.(*shared.CSVSourceDataFormat)
		Expect(suc).To(BeTrue())
		input := config.GetForeignInput()
		Expect(config.Input.Content.GetColumns()).NotTo(BeNil())
		Expect(input.ErrorLimit).To(Equal(shared.ErrorLimit("25")))
		Expect(config.Output.Table).To(Equal("s3_target"))

		//Use default value
		Expect(config.GetGreenplumOutput().Schema).To(Equal("public"))
		Expect(len(config.GetGreenplumOutput().Mapping)).To(Equal(0))
		Expect(len(config.GetGreenplumOutputs()[0].Mapping)).To(Equal(0))
		Expect(config.GetMetadata().Schema).To(Equal("public"))
		Expect(config.GetPrepareStatement()).To(Equal(""))
		Expect(config.GetTeardownStatement()).To(Equal(""))
	})

	It("yaml file missing url", func() {
		data := readTestConfig("config_test_missing_url.yml")
		config, ok := parse.OmniParseToS3(data)
		Expect(config).To(BeNil())
		Expect(ok).To(BeFalse())
	})

	It("yaml file has wrong url", func() {
		data := readTestConfig("config_test_wrong_url.yml")
		config, ok := parse.OmniParseToS3(data)
		Expect(config).To(BeNil())
		Expect(ok).To(BeFalse())
	})

	It("meta no value", func() {
		data := readTestConfig("config_test_input_with_no_value.yml")
		config, ok := parse.OmniParseToS3(data)
		Expect(config).To(BeNil())
		Expect(ok).To(BeFalse())
	})

	It("CSV with delimiter option", func() {
		data := readTestConfig("config_test_simple_correct_with_delimiter_option.yml")
		config, re := parse.OmniParseToS3(data)
		Expect(re).To(BeTrue())
		v, ok := config.Input.Content.(*shared.CSVSourceDataFormat)
		Expect(ok).To(BeTrue())
		Expect(v.Delimiter).To(Equal(` `))
	})

	It("get config key", func() {
		data := readTestConfig("config_test_simple_correct.yml")
		config, ok := parse.OmniParseToS3(data)
		Expect(ok).To(BeTrue())
		key := config.GetConfigKey()
		key0 := config.GetConfigKeyByID(0)
		Expect(key).To(Equal(key0))
	})

	It("get error limit", func() {
		data := readTestConfig("config_test_simple_correct.yml")
		config, ok := parse.OmniParseToS3(data)
		Expect(ok).To(BeTrue())
		got := config.GetForeignInput().ErrorLimit
		Expect(got).To(BeEquivalentTo("25"))
		Expect(got).To(Equal(shared.ErrorLimit("25")))
	})

	It("get filter", func() {
		data := readTestConfig("config_test_simple_correct.yml")
		config, ok := parse.OmniParseToS3(data)
		Expect(ok).To(BeTrue())
		got := config.GetForeignInput().Filter
		Expect(got).To(Equal("test_filter"))
	})

	It("get schedule", func() {
		data := readTestConfig("config_test_simple_correct.yml")
		config, ok := parse.OmniParseToS3(data)
		Expect(ok).To(BeTrue())
		got := config.GetSchedule()
		Expect(got.MaxRetries).To(Equal(3))
		Expect(got.RetryInterval).To(Equal("15s"))
	})

	It("get prepare and teardown task", func() {
		data := readTestConfig("config_test_correct_task.yml")
		config, ok := parse.OmniParseToS3(data)
		Expect(ok).To(BeTrue())
		got := config.GetPrepareStatement()
		Expect(got).To(Equal("UDF_OR_SQL_TO_RUN"))
		got = config.GetTeardownStatement()
		Expect(got).To(Equal("UDF_OR_SQL_TO_RUN"))
	})

	It("parse correct yaml with param file", func() {
		data := readTestConfig("config_test_correct_with_param.yml")
		config, ok := parse.OmniParseToS3(data)
		Expect(ok).To(BeTrue())
		Expect(config.DBConnection.Database).To(Equal("postgres"))
		Expect(config.DBConnection.User).To(Equal("zhaorui"))
		Expect(config.DBConnection.Password).To(Equal("password"))
		Expect(config.DBConnection.Host).To(Equal("localhost"))
		Expect(config.DBConnection.Port).To(Equal(6000))
		Expect(config.Source.URL).To(Equal("s3://s3-us-east-1.amazonaws.com/us-east-1.s3test.pivotal.io/regress/small17/data0000 section=hello"))

		param := config.Source.S3Param
		Expect(param).NotTo(Equal(nil))
		Expect(param.Version).To(Equal("1"))
		Expect(param.AccessID).To(Equal("123"))
		Expect(param.Secret).To(Equal("456"))
		Expect(param.Token).To(Equal("789"))
		Expect(param.ChunkSize).To(BeEquivalentTo(4096))
		Expect(param.ThreadNum).To(BeEquivalentTo(4))
		Expect(param.NewLine).To(Equal("\n"))
		Expect(*param.AutoCompress).To(Equal(false))
		Expect(param.LogLevel).To(Equal("debug"))
		Expect(param.LogType).To(Equal("internal"))
		Expect(param.LogServerHost).To(Equal("127.0.0.1"))
		Expect(param.LogServerPort).To(BeEquivalentTo(9999))
		Expect(*param.Encryption).To(Equal(false))
		Expect(param.Proxy).To(Equal("S5://xxxx"))
		Expect(*param.VerifyCert).To(Equal(false))
		Expect(param.ServerSideEncryption).To(Equal("fake"))
		Expect(param.LowSpeedLimit).To(BeEquivalentTo(1))
		Expect(param.LowSpeedTime).To(BeEquivalentTo(2))
	})
	It("compare s3param ini string", func() {
		data := readTestConfig("config_test_correct_with_param.yml")
		config, ok := parse.OmniParseToS3(data)
		Expect(ok).To(BeTrue())
		inistring := config.Source.S3Param.Format2Ini()
		Expect(inistring).To(Equal(target_ini1))
	})
})
