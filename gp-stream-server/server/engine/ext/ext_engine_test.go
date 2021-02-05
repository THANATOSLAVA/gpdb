package ext_test

import (
	"fmt"

	gomock "github.com/golang/mock/gomock"
	"github.com/pivotal/gp-stream-server/common/jobconfig/kafkaconfig"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	mock "github.com/pivotal/gp-stream-server/mocks"
	"github.com/pivotal/gp-stream-server/server/engine/ext"
	"github.com/pivotal/gp-stream-server/server/format"
	"github.com/pivotal/gp-stream-server/utils/db"
	"github.com/pivotal/gp-stream-server/utils/exttable"
	"github.com/pivotal/gp-stream-server/utils/testhelper"
	"github.com/pivotal/gp-stream-server/version"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
)

var _ = Describe("external table engine test", func() {
	Describe("helper functions test", func() {
		It("GetTableElementList returns column clause for create external table", func() {
			columns := []shared.Column{
				{Name: "a", Type: "int"},
				{Name: "b", Type: "int"},
			}
			Expect(ext.GetTableElementList(columns)).To(Equal("a int, b int"))
		})

		It("GetTableElementList returns column clause with ignored for create external table", func() {
			columns := []shared.Column{
				{Name: "a", Type: "int"},
				{Name: "__IGNORED__", Type: "int"},
				{Name: "b", Type: "int"},
				{Name: "__IGNORED__", Type: "int"},
			}
			Expect(ext.GetTableElementList(columns)).To(Equal("a int, __IGNORED__1 int, b int, __IGNORED__2 int"))
		})

		It("getColumnList returns nil if both input and mapping are empty", func() {
			output := &shared.ConfigOutput{}
			mapping := ext.ParseColumnList(nil, output)
			Expect(len(mapping)).To(Equal(0))
		})

		It("getColumnList returns columns if mapping is empty and input is not empty", func() {
			columns := []shared.Column{
				{Name: "a", Type: "int"},
				{Name: "b", Type: "int"},
			}
			output := &shared.ConfigOutput{}
			mapping := ext.ParseColumnList(columns, output)

			Expect(len(mapping)).To(Equal(2))
			Expect(mapping["a"]).To(Equal("a"))
			Expect(mapping["b"]).To(Equal("b"))
		})

		It("getColumnList ignores input column returns comma separted ext columns ", func() {
			columns := []shared.Column{
				{Name: "a", Type: "int"},
				{Name: "__IGNORED__", Type: "int"},
				{Name: "b", Type: "int"},
				{Name: "__IGNORED__", Type: "int"},
			}
			output := &shared.ConfigOutput{}
			mapping := ext.ParseColumnList(columns, output)

			Expect(len(mapping)).To(Equal(2))
			Expect(mapping["a"]).To(Equal("a"))
			Expect(mapping["b"]).To(Equal("b"))
		})

		It("getColumnList returns comma separted expression if input is empty and mapping is not empty", func() {
			output := &shared.ConfigOutput{
				Mapping: []shared.ColumnMap{
					{Name: "a", Expression: "a+1"},
					{Name: "b", Expression: "b*2"},
				},
			}
			mapping := ext.ParseColumnList(nil, output)

			Expect(len(mapping)).To(Equal(2))
			Expect(mapping["a"]).To(Equal("a+1"))
			Expect(mapping["b"]).To(Equal("b*2"))
		})

		It("getColumnList returns comma separted expression if input and mapping are configured", func() {
			columns := []shared.Column{
				{Name: "a", Type: "int"},
				{Name: "__IGNORED__", Type: "int"},
				{Name: "b", Type: "int"},
				{Name: "__IGNORED__", Type: "int"},
			}
			output := &shared.ConfigOutput{
				Mapping: []shared.ColumnMap{
					{Name: "a", Expression: "a+1"},
					{Name: "b", Expression: "b*2"},
				},
			}
			mapping := ext.ParseColumnList(columns, output)
			Expect(len(mapping)).To(Equal(2))
			Expect(mapping["a"]).To(Equal("a+1"))
			Expect(mapping["b"]).To(Equal("b*2"))
		})
	})

	Describe("prepareTables tests", func() {
		var ctrl *gomock.Controller
		var conn *mock.MockGPDBConnection
		BeforeEach(func() {
			ctrl = gomock.NewController(T)
			conn = mock.NewMockGPDBConnection(ctrl)
		})
		AfterEach(func() {
			fmt.Println(CurrentGinkgoTestDescription().TestText)
			ctrl.Finish()
		})
		It("Invalid ERROR_LIMIT", func() {
			source := &shared.CSVFormat{}
			output := &shared.ConfigOutput{
				Schema: "public",
			}
			jc := &ext.ExternalTableEngineConfig{
				ExtTableConfig: exttable.ExternalTableConfig{
					ErrorLimit: "abc",
				},
				Reuse: true,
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
				ExtTableConfig: exttable.ExternalTableConfig{
					GpfdistAddress: "127.0.0.1",
					Prefix:         "extengine",
					ErrorLimit:     "25",
				},
				Reuse: true,
			}
			schema := "test"
			conn.EXPECT().GetExtTableInfo(schema, gomock.Any()).Return(nil, nil)
			m := &testhelper.RegexMatcher{Re: "CREATE EXTERNAL TABLE .* LOG ERRORS SEGMENT REJECT LIMIT"}
			conn.EXPECT().Exec(m).Return(nil, nil)
			_, err = ext.PrepareExtTable(conn, schema, format, output, jc)
			Expect(err).To(BeNil())
		})

		It("prepare tables for insert, NoReuse, with persistent error log support", func() {
			source := &shared.CSVFormat{}
			output := &shared.ConfigOutput{
				Table:  "tbl_1_column_text",
				Schema: "public",
			}
			format, err := format.NewSingleFormatContainer(source, kafkaconfig.DataLocationValue)
			Expect(err).To(BeNil())
			jc := &ext.ExternalTableEngineConfig{
				ExtTableConfig: exttable.ExternalTableConfig{
					GpfdistAddress: "127.0.0.1",
					Prefix:         "extengine",
					ErrorLimit:     "25",
				},
				Reuse: false,
			}
			m := &testhelper.SubstringMatcher{SubString: "DROP EXTERNAL TABLE IF EXISTS"}
			conn.EXPECT().Exec(m).Return(nil, nil)
			conn.EXPECT().HasPersistentErrorLogSupport().Return(true, nil)
			rm := &testhelper.RegexMatcher{Re: "CREATE EXTERNAL TABLE .* LOG ERRORS PERSISTENTLY SEGMENT REJECT LIMIT"}
			conn.EXPECT().Exec(rm).Return(nil, nil)
			_, err = ext.PrepareExtTable(conn, "public", format, output, jc)
			Expect(err).To(BeNil())
		})

		It("prepare tables for insert, NoReuse, without persistent error log support", func() {
			source := &shared.CSVFormat{}
			output := &shared.ConfigOutput{
				Table:  "tbl_1_column_text",
				Schema: "public",
			}
			format, err := format.NewSingleFormatContainer(source, kafkaconfig.DataLocationValue)
			Expect(err).To(BeNil())
			jc := &ext.ExternalTableEngineConfig{
				ExtTableConfig: exttable.ExternalTableConfig{
					GpfdistAddress: "127.0.0.1",
					Prefix:         "extengine",
					ErrorLimit:     "25",
				},
				Reuse: false,
			}
			m := &testhelper.SubstringMatcher{SubString: "DROP EXTERNAL TABLE IF EXISTS"}
			conn.EXPECT().Exec(m).Return(nil, nil)
			conn.EXPECT().HasPersistentErrorLogSupport().Return(false, nil)
			rm := &testhelper.RegexMatcher{Re: "CREATE EXTERNAL TABLE .* LOG ERRORS SEGMENT REJECT LIMIT"}
			conn.EXPECT().Exec(rm).Return(nil, nil)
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
				ExtTableConfig: exttable.ExternalTableConfig{
					GpfdistAddress: "127.0.0.1",
					Prefix:         "extengine",
					ErrorLimit:     "25",
				},
				Reuse: true,
			}
			schema := "test"
			conn.EXPECT().GetExtTableInfo(schema, gomock.Any()).Return(nil, nil)
			m := &testhelper.RegexMatcher{Re: "CREATE EXTERNAL TABLE .* LOG ERRORS SEGMENT REJECT LIMIT"}
			conn.EXPECT().Exec(m).Return(nil, nil)
			_, err = ext.PrepareExtTable(conn, schema, format, output, jc)
			Expect(err).To(BeNil())
		})
	})

	Describe("ext engine test", func() {
		It("no input and output, describe target table", func() {
			ctrl := gomock.NewController(T)
			defer ctrl.Finish()
			conn := mock.NewMockGPDBConnection(ctrl)
			conn.EXPECT().Exec(gomock.Any()).Return(nil, nil)
			conn.EXPECT().HasPersistentErrorLogSupport().AnyTimes().Return(false, nil)
			conn.EXPECT().GetExtTableInfo(gomock.Any(), gomock.Any()).Return(nil, nil)
			config := &ext.ExternalTableEngineConfig{
				Reuse: true,
			}
			e := ext.NewExternalTableEngine(conn, config)
			cfg := kafkaconfig.Config{
				Output: shared.ConfigOutput{
					Mode:   "insert",
					Schema: "schema",
					Table:  "test",
				},
			}
			source := &shared.CSVFormat{}
			columnType := mock.NewMockColumnType(ctrl)
			columnType.EXPECT().Name().Return("a")
			format, _ := format.NewSingleFormatContainer(source, kafkaconfig.DataLocationValue)
			conn.EXPECT().DescribeTable("schema", "test").Return([]db.ColumnType{columnType}, nil)
			err := e.InitEngineExecutor(&cfg, format)
			Expect(err).To(BeNil())
		})
	})

	Describe("Check extension versiontest", func() {
		var ctrl *gomock.Controller
		var conn *mock.MockGPDBConnection

		BeforeEach(func() {
			ctrl = gomock.NewController(T)
			conn = mock.NewMockGPDBConnection(ctrl)
		})

		AfterEach(func() {
			ctrl.Finish()
		})

		It("Extension too old, doesn't have gpfmt_version()", func() {
			conn.EXPECT().GetGpfmtVersion().Return("", fmt.Errorf("Unknown UDF gpfmt_version"))
			config := &ext.ExternalTableEngineConfig{}
			e := ext.NewExternalTableEngine(conn, config)
			err := e.Check()
			Expect(err).To(MatchError(ContainSubstring(ext.ErrMsgGpfmtTooOld)))

		})

		It("Mismatched extension version string", func() {
			illVer := "420.38.65"
			conn.EXPECT().GetGpfmtVersion().Return(illVer, nil)
			config := &ext.ExternalTableEngineConfig{}
			e := ext.NewExternalTableEngine(conn, config)
			err := e.Check()
			Expect(err).To(MatchError(ContainSubstring(fmt.Sprintf(ext.ErrMsgGpfmtVersionNotMatch, version.GetBuildTag(), illVer))))
		})
	})
})
