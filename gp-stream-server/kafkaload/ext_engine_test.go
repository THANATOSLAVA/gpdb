package kafkaload

import (
	"fmt"
	"path"
	"strings"

	gomock "github.com/golang/mock/gomock"
	"github.com/pivotal/gp-stream-server/common/jobconfig/kafkaconfig"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	"github.com/pivotal/gp-stream-server/kafkaload/format"
	"github.com/pivotal/gp-stream-server/utils/db"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
)

var _ = Describe("external table engine test", func() {
	Describe("helper functions test", func() {
		It("getTableElementList returns column clause for create external table", func() {
			input := shared.ConfigInput{
				Option: shared.ConfigInputOption{
					Columns: []shared.Column{
						shared.Column{Name: "a", Type: "int"},
						shared.Column{Name: "b", Type: "int"},
					},
				},
			}
			Expect(getTableElementList(&input)).To(Equal("a int, b int"))
		})

		It("getTableElementList returns column clause with ignored for create external table", func() {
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
			Expect(getTableElementList(&input)).To(Equal("a int, __IGNORED__1 int, b int, __IGNORED__2 int"))
		})

		It("getColumnList returns nil if both input and mapping are empty", func() {
			input := &shared.ConfigInput{}
			output := &kafkaconfig.ConfigKafkaOutput{}
			targetColumnList, extColumnList := parseColumnList(input, output)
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
			output := &kafkaconfig.ConfigKafkaOutput{}
			targetColumnList, extColumnList := parseColumnList(input, output)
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
			output := &kafkaconfig.ConfigKafkaOutput{}
			_, extColumnList := parseColumnList(input, output)
			Expect(len(extColumnList)).To(Equal(2))
			Expect(extColumnList[0]).To(Equal("a"))
			Expect(extColumnList[1]).To(Equal("b"))
		})

		It("getColumnList returns comma separted expression if input is empty and mapping is not empty", func() {
			input := &shared.ConfigInput{}
			output := &kafkaconfig.ConfigKafkaOutput{
				Mapping: []kafkaconfig.ColumnMap{
					kafkaconfig.ColumnMap{Name: "a", Expression: "a+1"},
					kafkaconfig.ColumnMap{Name: "b", Expression: "b*2"},
				},
			}
			targetColumnList, extColumnList := parseColumnList(input, output)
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
			output := &kafkaconfig.ConfigKafkaOutput{
				Mapping: []kafkaconfig.ColumnMap{
					kafkaconfig.ColumnMap{Name: "a", Expression: "a+1"},
					kafkaconfig.ColumnMap{Name: "b", Expression: "b*2"},
				},
			}
			targetColumnList, extColumnList := parseColumnList(input, output)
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
			output := &kafkaconfig.ConfigKafkaOutput{}
			jc := &JobConfig{}

			_, err := prepareExtTable(conn, "", input, output, jc)
			Expect(err.Error()).To(ContainSubstring(msgErrorLimitIsInvalid))
		})

		It("Invalid ERROR_LIMIT with %", func() {
			input := &shared.ConfigInput{
				ErrorLimit: "abc%",
			}
			output := &kafkaconfig.ConfigKafkaOutput{}
			jc := &JobConfig{}

			_, err := prepareExtTable(conn, "", input, output, jc)
			Expect(err.Error()).To(ContainSubstring(msgErrorLimitIsInvalid))
		})

		It("prepare tables for insert", func() {
			configFilePath := path.Join("config", "job_test_csv.yml")
			config, err := kafkaconfig.ParseConfig(configFilePath)
			if err != nil {
				Fail(err.Error())
			}
			input := &config.Kafka.Input
			output := &config.Kafka.Output
			format, err := format.NewFormat(&input.Option)
			Expect(err).To(BeNil())
			jc := &JobConfig{
				GpfdistAddress: "127.0.0.1",
				Prefix:         "extengine",
				Format:         format,
			}
			schema := "test"
			conn.EXPECT().CheckTableExist(schema, gomock.Any()).Return(false, nil)
			m := &SubstringMatcher{"CREATE EXTERNAL TABLE"}
			conn.EXPECT().Exec(m).Return(nil, nil)
			prepareExtTable(conn, schema, input, output, jc)
		})

		It("prepare tables for insert, NoReuse", func() {
			configFilePath := path.Join("config", "job_test_csv.yml")
			config, err := kafkaconfig.ParseConfig(configFilePath)
			if err != nil {
				Fail(err.Error())
			}
			input := &config.Kafka.Input
			output := &config.Kafka.Output
			format, err := format.NewFormat(&input.Option)
			Expect(err).To(BeNil())
			jc := &JobConfig{
				GpfdistAddress: "127.0.0.1",
				Prefix:         "extengine",
				NoReuse:        true,
				Format:         format,
			}
			m := &SubstringMatcher{"DROP EXTERNAL TABLE IF EXISTS"}
			conn.EXPECT().Exec(m).Return(nil, nil)
			m = &SubstringMatcher{"CREATE EXTERNAL TABLE"}
			conn.EXPECT().Exec(m).Return(nil, nil)
			prepareExtTable(conn, "public", input, output, jc)
		})

		It("prepare tables for merge", func() {
			configFilePath := path.Join("config", "simple_correct_merge.yml")
			config, err := kafkaconfig.ParseConfig(configFilePath)
			if err != nil {
				Fail(err.Error())
			}
			input := &config.Kafka.Input
			output := &config.Kafka.Output
			format, err := format.NewFormat(&input.Option)
			Expect(err).To(BeNil())
			jc := &JobConfig{
				GpfdistAddress: "127.0.0.1",
				Prefix:         "extengine",
				Format:         format,
			}
			schema := "test"
			conn.EXPECT().CheckTableExist(schema, gomock.Any()).Return(false, nil)
			m := &SubstringMatcher{"CREATE EXTERNAL TABLE"}
			conn.EXPECT().Exec(m).Return(nil, nil)
			prepareExtTable(conn, schema, input, output, jc)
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
