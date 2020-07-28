package ext_test

import (
	"fmt"
	"strings"

	gomock "github.com/golang/mock/gomock"
	"github.com/pivotal/gp-stream-server/common/jobconfig/kafkaconfig"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	"github.com/pivotal/gp-stream-server/server/engine/ext"
	"github.com/pivotal/gp-stream-server/server/format"
	"github.com/pivotal/gp-stream-server/utils/db"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
)

var _ = Describe("external table engine test", func() {
	Describe("helper functions test", func() {
		It("GetTableElementList returns column clause for create external table", func() {
			columns := []shared.Column{
				shared.Column{Name: "a", Type: "int"},
				shared.Column{Name: "b", Type: "int"},
			}
			Expect(ext.GetTableElementList(columns)).To(Equal("a int, b int"))
		})

		It("GetTableElementList returns column clause with ignored for create external table", func() {
			columns := []shared.Column{
				shared.Column{Name: "a", Type: "int"},
				shared.Column{Name: "__IGNORED__", Type: "int"},
				shared.Column{Name: "b", Type: "int"},
				shared.Column{Name: "__IGNORED__", Type: "int"},
			}
			Expect(ext.GetTableElementList(columns)).To(Equal("a int, __IGNORED__1 int, b int, __IGNORED__2 int"))
		})

		It("getColumnList returns nil if both input and mapping are empty", func() {
			output := &shared.ConfigOutput{}
			targetColumnList, extColumnList := ext.ParseColumnList(nil, output)
			Expect(targetColumnList).To(BeNil())
			Expect(extColumnList).To(BeNil())
		})

		It("getColumnList returns columns if mapping is empty and input is not empty", func() {
			columns := []shared.Column{
				shared.Column{Name: "a", Type: "int"},
				shared.Column{Name: "b", Type: "int"},
			}
			output := &shared.ConfigOutput{}
			targetColumnList, extColumnList := ext.ParseColumnList(columns, output)
			Expect(len(targetColumnList)).To(Equal(2))
			Expect(targetColumnList[0]).To(Equal("a"))
			Expect(targetColumnList[1]).To(Equal("b"))
			Expect(len(extColumnList)).To(Equal(2))
			Expect(extColumnList[0]).To(Equal("a"))
			Expect(extColumnList[1]).To(Equal("b"))
		})

		It("getColumnList ignores input column returns comma separted ext columns ", func() {
			columns := []shared.Column{
				shared.Column{Name: "a", Type: "int"},
				shared.Column{Name: "__IGNORED__", Type: "int"},
				shared.Column{Name: "b", Type: "int"},
				shared.Column{Name: "__IGNORED__", Type: "int"},
			}
			output := &shared.ConfigOutput{}
			_, extColumnList := ext.ParseColumnList(columns, output)
			Expect(len(extColumnList)).To(Equal(2))
			Expect(extColumnList[0]).To(Equal("a"))
			Expect(extColumnList[1]).To(Equal("b"))
		})

		It("getColumnList returns comma separted expression if input is empty and mapping is not empty", func() {
			output := &shared.ConfigOutput{
				Mapping: []shared.ColumnMap{
					shared.ColumnMap{Name: "a", Expression: "a+1"},
					shared.ColumnMap{Name: "b", Expression: "b*2"},
				},
			}
			targetColumnList, extColumnList := ext.ParseColumnList(nil, output)
			Expect(len(targetColumnList)).To(Equal(2))
			Expect(targetColumnList[0]).To(Equal("a"))
			Expect(targetColumnList[1]).To(Equal("b"))
			Expect(len(extColumnList)).To(Equal(2))
			Expect(extColumnList[0]).To(Equal("a+1"))
			Expect(extColumnList[1]).To(Equal("b*2"))
		})

		It("getColumnList returns comma separted expression if input and mapping are configured", func() {
			columns := []shared.Column{
				shared.Column{Name: "a", Type: "int"},
				shared.Column{Name: "__IGNORED__", Type: "int"},
				shared.Column{Name: "b", Type: "int"},
				shared.Column{Name: "__IGNORED__", Type: "int"},
			}
			output := &shared.ConfigOutput{
				Mapping: []shared.ColumnMap{
					shared.ColumnMap{Name: "a", Expression: "a+1"},
					shared.ColumnMap{Name: "b", Expression: "b*2"},
				},
			}
			targetColumnList, extColumnList := ext.ParseColumnList(columns, output)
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
			source := &shared.CSVFormat{}
			output := &shared.ConfigOutput{}
			jc := &ext.ExternalTableEngineConfig{
				ErrorLimit: "abc",
			}

			format, err := format.NewSingleFormatContainer(source, kafkaconfig.DataLocationValue)
			Expect(err).To(BeNil())
			_, err = ext.PrepareExtTable(conn, "", format, output, jc)
			Expect(err).To(Equal(shared.ErrLimitInvalid))
		})

		It("prepare tables for insert", func() {
			source := &shared.CSVFormat{}
			output := &shared.ConfigOutput{
				Table:  "tbl_1_column_text",
				Schema: "public",
			}

			format, err := format.NewSingleFormatContainer(source, kafkaconfig.DataLocationValue)
			Expect(err).To(BeNil())
			jc := &ext.ExternalTableEngineConfig{
				GpfdistAddress: "127.0.0.1",
				Prefix:         "extengine",
				ErrorLimit:     "25",
			}
			schema := "test"
			conn.EXPECT().GetExtTableInfo(schema, gomock.Any()).Return(nil, nil)
			conn.EXPECT().HasPersistentErrorLogSupport().Return(true, nil)
			m := &SubstringMatcher{"CREATE EXTERNAL TABLE"}
			conn.EXPECT().Exec(m).Return(nil, nil)
			_, err = ext.PrepareExtTable(conn, schema, format, output, jc)
			Expect(err).To(BeNil())
		})

		It("prepare tables for insert, NoReuse", func() {
			source := &shared.CSVFormat{}
			output := &shared.ConfigOutput{
				Table:  "tbl_1_column_text",
				Schema: "public",
			}
			format, err := format.NewSingleFormatContainer(source, kafkaconfig.DataLocationValue)
			Expect(err).To(BeNil())
			jc := &ext.ExternalTableEngineConfig{
				GpfdistAddress: "127.0.0.1",
				Prefix:         "extengine",
				NoReuse:        true,
				ErrorLimit:     "25",
			}
			m := &SubstringMatcher{"DROP EXTERNAL TABLE IF EXISTS"}
			conn.EXPECT().Exec(m).Return(nil, nil)
			conn.EXPECT().HasPersistentErrorLogSupport().Return(true, nil)
			m = &SubstringMatcher{"CREATE EXTERNAL TABLE"}
			conn.EXPECT().Exec(m).Return(nil, nil)
			_, err = ext.PrepareExtTable(conn, "public", format, output, jc)
			Expect(err).To(BeNil())
		})

		It("prepare tables for merge", func() {
			source := &shared.CSVFormat{}
			output := &shared.ConfigOutput{
				Table:         "tbl_1_column_text",
				Schema:        "public",
				Mode:          "merge",
				MatchColumns:  []string{"a", "b"},
				UpdateColumns: []string{"c"},
			}
			format, err := format.NewSingleFormatContainer(source, kafkaconfig.DataLocationValue)
			Expect(err).To(BeNil())
			jc := &ext.ExternalTableEngineConfig{
				GpfdistAddress: "127.0.0.1",
				Prefix:         "extengine",
				ErrorLimit:     "25",
			}
			schema := "test"
			conn.EXPECT().GetExtTableInfo(schema, gomock.Any()).Return(nil, nil)
			conn.EXPECT().HasPersistentErrorLogSupport().Return(true, nil)
			m := &SubstringMatcher{"CREATE EXTERNAL TABLE"}
			conn.EXPECT().Exec(m).Return(nil, nil)
			_, err = ext.PrepareExtTable(conn, schema, format, output, jc)
			Expect(err).To(BeNil())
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
