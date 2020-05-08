package fileconfig

import (
	"io/ioutil"
	"path"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
)

func readTestConfig(configFile string) []byte {
	fullpath := path.Join("testdata", configFile)
	data, err := ioutil.ReadFile(fullpath)
	if err != nil {
		Fail(err.Error())
	}
	return data
}

var _ = Describe("config test", func() {
	It("parse correct yaml config file", func() {
		data := readTestConfig("config_test_simple_correct.yml")
		config, err := ParseConfig(data)
		Expect(err).To(BeNil())
		Expect(config.DBConnection.Database).To(Equal("testdb"))
		Expect(config.DBConnection.User).To(Equal("gpadmin"))
		Expect(config.DBConnection.Password).To(Equal("password"))
		Expect(config.DBConnection.Host).To(Equal("localhost"))
		Expect(config.DBConnection.Port).To(Equal(15432))
		Expect(config.Source.Url).To(Equal("file:///tmp/data.csv"))
		_, ok := config.Input.Content.(*shared.CSVFormat)
		Expect(ok).To(BeTrue())
		Expect(config.Input.Content.GetColumns()).To(Equal([]shared.Column{{Name: "c1", Type: "int"}, {Name: "c2", Type: "int"}}))
		Expect(config.Input.ErrorLimit).To(Equal(shared.ErrorLimit("25")))
		Expect(config.Output.Table).To(Equal("tbl_1_column_text"))

		//Use default value
		Expect(config.Output.Schema).To(Equal("public"))
		Expect(len(config.Output.Mapping)).To(Equal(0))
		Expect(config.Metadata.Schema).To(Equal("public"))
	})

	It("yaml file missing url", func() {
		data := readTestConfig("config_test_missing_url.yml")
		config, err := ParseConfig(data)
		Expect(config).To(BeNil())
		Expect(err).To(MatchError("missing Url"))
	})

	It("yaml file has wrong url", func() {
		data := readTestConfig("config_test_wrong_url.yml")
		config, err := ParseConfig(data)
		Expect(config).NotTo(BeNil())
		Expect(err).To(BeNil())

		err = config.Validate()
		Expect(err).To(MatchError(errWrongURL))
	})

	It("with meta", func() {
		data := readTestConfig("config_test_with_meta.yml")
		config, err := ParseConfig(data)
		Expect(err).To(BeNil())
		_, ok := config.Input.Meta.(*shared.JSONFormat)
		Expect(ok).To(BeTrue())
	})
})
