package ext_test

import (
	"fmt"
	"io/ioutil"
	"path"
	"strings"

	gomock "github.com/golang/mock/gomock"
	"github.com/pivotal/gp-stream-server/common/jobconfig/kafkaconfig"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	"github.com/pivotal/gp-stream-server/kafkaload/format"
	"github.com/pivotal/gp-stream-server/server/engine/ext"
	"github.com/pivotal/gp-stream-server/utils/db"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
)

var _ = Describe("external table engine test", func() {
	Describe("helper functions test", func() {
		It("GetTableElementList returns column clause for create external table", func() {
			input := shared.ConfigInput{
				Option: shared.ConfigInputOption{
					Columns: []shared.Column{
						shared.Column{Name: "a", Type: "int"},
						shared.Column{Name: "b", Type: "int"},
					},
				},
			}
			Expect(ext.GetTableElementList(&input)).To(Equal("a int, b int"))
		})

		It("GetTableElementList returns column clause with ignored for create external table", func() {
			input := shared.ConfigInput{
				Option: shared.ConfigInputOption{
					Columns: []shared.Column{
						shared.Column{Name: "a", Type: "int"},
						shared.Column{Name: "__IGNORED__", Type: "int"},
						shared.Column{Name: "b", Type: "int"},
						shared.Column{Name: "__IGNORED__", Type: "int"},
					},
				},
			}
			Expect(ext.GetTableElementList(&input)).To(Equal("a int, __IGNORED__1 int, b int, __IGNORED__2 int"))
		})

		It("getColumnList returns nil if both input and mapping are empty", func() {
			input := &shared.ConfigInput{}
			output := &shared.ConfigOutput{}
			targetColumnList, extColumnList := ext.ParseColumnList(input, output)
			Expect(targetColumnList).To(BeNil())
			Expect(extColumnList).To(BeNil())
		})

		It("getColumnList returns columns if mapping is empty and input is not empty", func() {
			input := &shared.ConfigInput{
				Option: shared.ConfigInputOption{
					Columns: []shared.Column{
						shared.Column{Name: "a", Type: "int"},
						shared.Column{Name: "b", Type: "int"},
					},
				},
			}
			output := &shared.ConfigOutput{}
			targetColumnList, extColumnList := ext.ParseColumnList(input, output)
			Expect(len(targetColumnList)).To(Equal(2))
			Expect(targetColumnList[0]).To(Equal("a"))
			Expect(targetColumnList[1]).To(Equal("b"))
			Expect(len(extColumnList)).To(Equal(2))
			Expect(extColumnList[0]).To(Equal("a"))
			Expect(extColumnList[1]).To(Equal("b"))
		})

		It("getColumnList ignores input column returns comma separted ext columns ", func() {
			input := &shared.ConfigInput{
				Option: shared.ConfigInputOption{
					Columns: []shared.Column{
						shared.Column{Name: "a", Type: "int"},
						shared.Column{Name: "__IGNORED__", Type: "int"},
						shared.Column{Name: "b", Type: "int"},
						shared.Column{Name: "__IGNORED__", Type: "int"},
					},
				},
			}
			output := &shared.ConfigOutput{}
			_, extColumnList := ext.ParseColumnList(input, output)
			Expect(len(extColumnList)).To(Equal(2))
			Expect(extColumnList[0]).To(Equal("a"))
			Expect(extColumnList[1]).To(Equal("b"))
		})

		It("getColumnList returns comma separted expression if input is empty and mapping is not empty", func() {
			input := &shared.ConfigInput{}
			output := &shared.ConfigOutput{
				Mapping: []shared.ColumnMap{
					shared.ColumnMap{Name: "a", Expression: "a+1"},
					shared.ColumnMap{Name: "b", Expression: "b*2"},
				},
			}
			targetColumnList, extColumnList := ext.ParseColumnList(input, output)
			Expect(len(targetColumnList)).To(Equal(2))
			Expect(targetColumnList[0]).To(Equal("a"))
			Expect(targetColumnList[1]).To(Equal("b"))
			Expect(len(extColumnList)).To(Equal(2))
			Expect(extColumnList[0]).To(Equal("a+1"))
			Expect(extColumnList[1]).To(Equal("b*2"))
		})

		It("getColumnList returns comma separted expression if input and mapping are configured", func() {
			input := &shared.ConfigInput{
				Option: shared.ConfigInputOption{
					Columns: []shared.Column{
						shared.Column{Name: "a", Type: "int"},
						shared.Column{Name: "__IGNORED__", Type: "int"},
						shared.Column{Name: "b", Type: "int"},
						shared.Column{Name: "__IGNORED__", Type: "int"},
					},
				},
			}
			output := &shared.ConfigOutput{
				Mapping: []shared.ColumnMap{
					shared.ColumnMap{Name: "a", Expression: "a+1"},
					shared.ColumnMap{Name: "b", Expression: "b*2"},
				},
			}
			targetColumnList, extColumnList := ext.ParseColumnList(input, output)
			Expect(len(targetColumnList)).To(Equal(2))
			Expect(targetColumnList[0]).To(Equal("a"))
			Expect(targetColumnList[1]).To(Equal("b"))
			Expect(len(extColumnList)).To(Equal(2))
			Expect(extColumnList[0]).To(Equal("a+1"))
			Expect(extColumnList[1]).To(Equal("b*2"))
		})
	})

	Describe("prepareTables tests", func() {
		var ctrl *gomock.Controller
		var conn *db.MockGPDBConnection
		BeforeEach(func() {
			ctrl = gomock.NewController(T)
			conn = db.NewMockGPDBConnection(ctrl)
		})
		AfterEach(func() {
			fmt.Println(CurrentGinkgoTestDescription().TestText)
			ctrl.Finish()
		})
		It("Invalid ERROR_LIMIT", func() {
			input := &shared.ConfigInput{
				ErrorLimit: "abc",
			}
			output := &shared.ConfigOutput{}
			jc := &ext.ExternalTableEngineConfig{}

			_, err := ext.PrepareExtTable(conn, "", input, output, jc)
			Expect(err.Error()).To(ContainSubstring(ext.MsgErrorLimitIsInvalid))
		})

		It("Invalid ERROR_LIMIT with %", func() {
			input := &shared.ConfigInput{
				ErrorLimit: "abc%",
			}
			output := &shared.ConfigOutput{}
			jc := &ext.ExternalTableEngineConfig{}

			_, err := ext.PrepareExtTable(conn, "", input, output, jc)
			Expect(err.Error()).To(ContainSubstring(ext.MsgErrorLimitIsInvalid))
		})

		parseConfigFile := func(configFile string) *kafkaconfig.Config {
			configFilePath := path.Join("testdata", configFile)
			data, err := ioutil.ReadFile(configFilePath)
			if err != nil {
				Fail(err.Error())
			}
			config, err := kafkaconfig.ParseConfig(data)
			if err != nil {
				Fail(err.Error())
			}
			return config
		}

		It("prepare tables for insert", func() {
			config := parseConfigFile("job_test_csv.yml")
			input := &config.Kafka.Input
			output := &config.Kafka.Output
			format, err := format.NewFormat(&input.Option)
			Expect(err).To(BeNil())
			jc := &ext.ExternalTableEngineConfig{
				GpfdistAddress: "127.0.0.1",
				Prefix:         "extengine",
				Format:         format,
			}
			schema := "test"
			conn.EXPECT().CheckTableExist(schema, gomock.Any()).Return(false, nil)
			m := &SubstringMatcher{"CREATE EXTERNAL TABLE"}
			conn.EXPECT().Exec(m).Return(nil, nil)
			ext.PrepareExtTable(conn, schema, input, output, jc)
		})

		It("prepare tables for insert, NoReuse", func() {
			config := parseConfigFile("job_test_csv.yml")
			input := &config.Kafka.Input
			output := &config.Kafka.Output
			format, err := format.NewFormat(&input.Option)
			Expect(err).To(BeNil())
			jc := &ext.ExternalTableEngineConfig{
				GpfdistAddress: "127.0.0.1",
				Prefix:         "extengine",
				NoReuse:        true,
				Format:         format,
			}
			m := &SubstringMatcher{"DROP EXTERNAL TABLE IF EXISTS"}
			conn.EXPECT().Exec(m).Return(nil, nil)
			m = &SubstringMatcher{"CREATE EXTERNAL TABLE"}
			conn.EXPECT().Exec(m).Return(nil, nil)
			ext.PrepareExtTable(conn, "public", input, output, jc)
		})

		It("prepare tables for merge", func() {
			config := parseConfigFile("simple_correct_merge.yml")
			input := &config.Kafka.Input
			output := &config.Kafka.Output
			format, err := format.NewFormat(&input.Option)
			Expect(err).To(BeNil())
			jc := &ext.ExternalTableEngineConfig{
				GpfdistAddress: "127.0.0.1",
				Prefix:         "extengine",
				Format:         format,
			}
			schema := "test"
			conn.EXPECT().CheckTableExist(schema, gomock.Any()).Return(false, nil)
			m := &SubstringMatcher{"CREATE EXTERNAL TABLE"}
			conn.EXPECT().Exec(m).Return(nil, nil)
			ext.PrepareExtTable(conn, schema, input, output, jc)
		})
	})
})

type SubstringMatcher struct {
	substring string
}

func (m *SubstringMatcher) Matches(x interface{}) bool {
	str, ok := x.(string)
	if !ok {
		return false
	}
	return strings.Contains(str, m.substring)
}

// String describes what the matcher matches.
func (m *SubstringMatcher) String() string {
	return m.substring
}
