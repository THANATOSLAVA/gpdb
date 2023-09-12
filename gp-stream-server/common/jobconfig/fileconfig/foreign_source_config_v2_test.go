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
		config, err := ParseForeignSourceJobConfigOfV2(data)
		Expect(err).To(BeNil())
		Expect(config.DBConnection.Database).To(Equal("testdb"))
		Expect(config.DBConnection.User).To(Equal("gpadmin"))
		Expect(config.DBConnection.Password).To(Equal("password"))
		Expect(shared.IsPasswordShadowed(config.DBConnection.Password)).To(BeFalse())
		Expect(config.DBConnection.Host).To(Equal("localhost"))
		Expect(config.DBConnection.Port).To(Equal(15432))
		Expect(config.Source.URL).To(Equal("file:///tmp/data.csv"))
		_, ok := config.Input.Content.(*shared.CSVSourceDataFormat)
		Expect(ok).To(BeTrue())
		input := config.GetForeignInput()
		Expect(config.Input.Content.GetColumns()).To(Equal([]shared.Column{{Name: "c1", Type: "int"}, {Name: "c2", Type: "int"}}))
		Expect(input.Encoding).To(Equal("UTF8"))
		Expect(input.ErrorLimit).To(Equal(shared.ErrorLimit("25")))
		Expect(config.Output.Table).To(Equal("tbl_1_column_text"))

		//Use default value
		Expect(config.Output.Schema).To(Equal("public"))
		Expect(len(config.Output.Mapping)).To(Equal(0))
		Expect(config.Metadata.Schema).To(Equal("public"))
	})

	It("yaml file missing url and exec", func() {
		data := readTestConfig("config_test_missing_url.yml")
		config, err := ParseForeignSourceJobConfigOfV2(data)
		Expect(config).To(BeNil())
		Expect(err).To(MatchError("Source must include one of URL or EXEC"))
	})

	It("File url and EXEC can only exist one", func() {
		data := readTestConfig("config_test_both_url_exec.yml")
		config, err := ParseForeignSourceJobConfigOfV2(data)
		Expect(config).To(BeNil())
		Expect(err).To(MatchError("File url and EXEC can only exist one"))
	})

	It("Exec command not exist", func() {
		data := readTestConfig("config_test_exec_notexist.yml")
		config, err := ParseForeignSourceJobConfigOfV2(data)
		Expect(config).To(BeNil())
		Expect(err).To(MatchError("Exec command not exist"))
	})

	It("yaml file has wrong url", func() {
		data := readTestConfig("config_test_wrong_url.yml")
		config, err := ParseForeignSourceJobConfigOfV2(data)
		Expect(config).To(BeNil())
		Expect(err).To(MatchError(errWrongURL))
	})

	It("csv with meta", func() {
		data := readTestConfig("config_test_csv_with_meta.yml")
		_, err := ParseForeignSourceJobConfigOfV2(data)
		Expect(err).To(Equal(errCSVNotSupported))
	})

	It("meta no value", func() {
		data := readTestConfig("config_test_meta_with_no_value.yml")
		_, err := ParseForeignSourceJobConfigOfV2(data)
		Expect(err).To(Equal(errMissingInputValue))
	})

	It("json with meta", func() {
		data := readTestConfig("config_test_json_with_meta.yml")
		config, err := ParseForeignSourceJobConfigOfV2(data)
		Expect(err).To(BeNil())
		fmt1, ok := config.Input.Content.(*shared.JSONSourceDataFormat)
		Expect(ok).To(BeTrue())
		Expect(fmt1.Column.Name).To(Equal("c1"))
		Expect(fmt1.Column.Type).To(Equal("JSON"))
		fmt2, ok := config.Input.Meta.(*shared.JSONSourceDataFormat)
		Expect(ok).To(BeTrue())
		Expect(fmt2.Column.Name).To(Equal("c2"))
		Expect(fmt2.Column.Type).To(Equal("JSON"))
	})

	It("CSV with delimiter option", func() {
		data := readTestConfig("config_test_simple_correct_with_delimiter_option.yml")
		config, err := ParseForeignSourceJobConfigOfV2(data)
		Expect(err).To(BeNil())
		v, ok := config.Input.Content.(*shared.CSVSourceDataFormat)
		Expect(ok).To(BeTrue())
		Expect(v.Delimiter).To(Equal(`\x1f`))
	})

	It("get config key", func() {
		data := readTestConfig("config_test_simple_correct.yml")
		config, err := ParseForeignSourceJobConfigOfV2(data)
		Expect(err).To(BeNil())
		key := config.GetConfigKey()
		key0 := config.GetConfigKeyByID(0)
		Expect(key).To(Equal(key0))
	})

	It("get encoding", func() {
		data := readTestConfig("config_test_simple_correct.yml")
		config, err := ParseForeignSourceJobConfigOfV2(data)
		Expect(err).To(BeNil())
		got := config.GetEncoding()
		Expect(got).To(Equal("UTF8"))
	})

	It("get error limit", func() {
		data := readTestConfig("config_test_simple_correct.yml")
		config, err := ParseForeignSourceJobConfigOfV2(data)
		Expect(err).To(BeNil())
		got := config.GetErrLimit()
		Expect(got).To(Equal("25"))
	})

	It("get filter", func() {
		data := readTestConfig("config_test_simple_correct.yml")
		config, err := ParseForeignSourceJobConfigOfV2(data)
		Expect(err).To(BeNil())
		got := config.GetFilter()
		filter := `c1 > 5 and c2 < 100`
		Expect(got).To(Equal(filter))
	})

	It("get output filter", func() {
		data := readTestConfig("config_test_simple_correct.yml")
		config, err := ParseForeignSourceJobConfigOfV2(data)
		Expect(err).To(BeNil())
		got := config.GetOutputFilter()
		filter := `c1 < 10 and c2 > 50`
		Expect(got).To(Equal(filter))
	})

	It("get task", func() {
		data := readTestConfig("config_test_with_task.yml")
		config, err := ParseForeignSourceJobConfigOfV2(data)
		Expect(err).To(BeNil())
		got := config.GetPrepareStatement()
		Expect(got).To(Equal("UDF_OR_SQL_TO_RUN"))
		got = config.GetTeardownStatement()
		Expect(got).To(Equal("UDF_OR_SQL_TO_RUN"))
	})

	It("get exec", func() {
		data := readTestConfig("config_test_with_exec.yml")
		config, err := ParseForeignSourceJobConfigOfV2(data)
		Expect(err).To(BeNil())
		file := config.Source.GetFilePath()
		cmd, workdir := config.Source.GetCmd()
		Expect(file).To(Equal(""))
		Expect(cmd).To(Equal("cat ${CWD}f4.txt \"/tmp/csv data.csv\""))
		Expect(workdir).To(Equal("/home/gpadmin/tmp"))
	})
})
