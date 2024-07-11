package ext_test

import (
	"context"
	"database/sql"
	"fmt"
	"math/rand"

	. "github.com/pivotal/gp-stream-server/server/engine/ext"

	"github.com/blang/semver"
	"github.com/golang/mock/gomock"
	"github.com/greenplum-db/pq"
	"github.com/pivotal/gp-stream-server/common/jobconfig/kafkaconfig"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	mock "github.com/pivotal/gp-stream-server/mocks"
	"github.com/pivotal/gp-stream-server/server/engine/executor"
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
			Expect(shared.FormatColumnsToString(columns)).To(Equal("a int, b int"))
		})

		It("GetTableElementList returns column clause with ignored for create external table", func() {
			columns := []shared.Column{
				{Name: "a", Type: "int"},
				{Name: "__IGNORED__", Type: "int"},
				{Name: "b", Type: "int"},
				{Name: "__IGNORED__", Type: "int"},
			}
			Expect(shared.FormatColumnsToString(columns)).To(Equal("a int, __IGNORED__1 int, b int, __IGNORED__2 int"))
		})

		It("getColumnList returns columns if mapping is empty and input is not empty", func() {
			columns := []shared.Column{
				{Name: "a", Type: "int"},
				{Name: "b", Type: "int"},
			}
			ctrl := gomock.NewController(T)
			defer ctrl.Finish()
			mockConn := mock.NewMockGPDBConnection(ctrl)
			mockConn.EXPECT().DescribeTable(gomock.Any(), gomock.Any()).Return(nil, nil)
			output := &shared.ConfigGreenplumOutput{}
			e := NewExternalTableEngineForTest(mockConn,
				&ExternalTableEngineConfig{},
				nil, nil, nil, nil, nil)

			mapping, err := TestFuncCreateMapping(e, "", columns, output)
			Expect(err).NotTo(HaveOccurred())

			simple := mapping.(*executor.SimpleExpressionMapping)
			Expect(len(simple.GetMapping())).To(Equal(2))
			Expect(simple.GetMapping()["a"]).To(Equal("a"))
			Expect(simple.GetMapping()["b"]).To(Equal("b"))
		})

		It("getColumnList ignores input column returns comma separted ext columns ", func() {
			columns := []shared.Column{
				{Name: "a", Type: "int"},
				{Name: "__IGNORED__", Type: "int"},
				{Name: "b", Type: "int"},
				{Name: "__IGNORED__", Type: "int"},
			}
			output := &shared.ConfigGreenplumOutput{}
			ctrl := gomock.NewController(T)
			defer ctrl.Finish()
			mockConn := mock.NewMockGPDBConnection(ctrl)
			mockConn.EXPECT().DescribeTable(gomock.Any(), gomock.Any()).Return(nil, nil)
			e := NewExternalTableEngineForTest(mockConn,
				&ExternalTableEngineConfig{},
				nil, nil, nil, nil, nil)

			mapping, err := TestFuncCreateMapping(e, "", columns, output)
			Expect(err).NotTo(HaveOccurred())

			simple := mapping.(*executor.SimpleExpressionMapping)

			Expect(len(simple.GetMapping())).To(Equal(2))
			Expect(simple.GetMapping()["a"]).To(Equal("a"))
			Expect(simple.GetMapping()["b"]).To(Equal("b"))
		})

		It("getColumnList returns comma separted expression if input is empty and mapping is not empty", func() {
			output := &shared.ConfigGreenplumOutput{
				Mapping: []shared.ColumnMap{
					{Name: "a", Expression: "a+1"},
					{Name: "b", Expression: "b*2"},
				},
			}
			ctrl := gomock.NewController(T)
			defer ctrl.Finish()
			mockConn := mock.NewMockGPDBConnection(ctrl)
			mockConn.EXPECT().DescribeTable(gomock.Any(), gomock.Any()).Return(nil, nil)
			e := NewExternalTableEngineForTest(mockConn,
				&ExternalTableEngineConfig{},
				nil, nil, nil, nil, nil)
			mapping, err := TestFuncCreateMapping(e, "", nil, output)
			Expect(err).NotTo(HaveOccurred())
			simple := mapping.(*executor.SimpleExpressionMapping)

			Expect(len(simple.GetMapping())).To(Equal(2))
			Expect(simple.GetMapping()["a"]).To(Equal("a+1"))
			Expect(simple.GetMapping()["b"]).To(Equal("b*2"))
		})

		It("getColumnList returns comma separted expression if input and mapping are configured", func() {
			columns := []shared.Column{
				{Name: "a", Type: "int"},
				{Name: "__IGNORED__", Type: "int"},
				{Name: "b", Type: "int"},
				{Name: "__IGNORED__", Type: "int"},
			}
			output := &shared.ConfigGreenplumOutput{
				Mapping: []shared.ColumnMap{
					{Name: "a", Expression: "a+1"},
					{Name: "b", Expression: "b*2"},
				},
			}
			ctrl := gomock.NewController(T)
			defer ctrl.Finish()
			mockConn := mock.NewMockGPDBConnection(ctrl)
			mockConn.EXPECT().DescribeTable(gomock.Any(), gomock.Any()).Return(nil, nil)
			e := NewExternalTableEngineForTest(mockConn,
				&ExternalTableEngineConfig{},
				nil, nil, nil, nil, nil)
			mapping, err := TestFuncCreateMapping(e, "", columns, output)
			Expect(err).NotTo(HaveOccurred())
			simple := mapping.(*executor.SimpleExpressionMapping)

			Expect(len(simple.GetMapping())).To(Equal(2))
			Expect(simple.GetMapping()["a"]).To(Equal("a+1"))
			Expect(simple.GetMapping()["b"]).To(Equal("b*2"))
		})

		It("create mapping error if both output.mapping and output.transformer exists", func() {
			columns := []shared.Column{
				{Name: "a", Type: "int"},
				{Name: "__IGNORED__", Type: "int"},
				{Name: "b", Type: "int"},
				{Name: "__IGNORED__", Type: "int"},
			}
			output := &shared.ConfigGreenplumOutput{
				Mapping: []shared.ColumnMap{
					{Name: "a", Expression: "a+1"},
					{Name: "b", Expression: "b*2"},
				},
				Transformer: &shared.ConfigUDFTransformer{},
			}
			ctrl := gomock.NewController(T)
			defer ctrl.Finish()
			mockConn := mock.NewMockGPDBConnection(ctrl)
			mockConn.EXPECT().DescribeTable(gomock.Any(), gomock.Any()).Return(nil, nil)
			e := NewExternalTableEngineForTest(mockConn,
				&ExternalTableEngineConfig{},
				nil, nil, nil, nil, nil)
			_, err := TestFuncCreateMapping(e, "", columns, output)
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(Equal("config mapping and transformer conflict, you should just config one of them"))
		})
		It("create mapping if output.transformer!=nil", func() {
			output := &shared.ConfigGreenplumOutput{
				Transformer: &shared.ConfigUDFTransformer{
					Transform:  "add",
					Properties: map[string]string{"k": "v"},
					Columns:    []string{"a", "b"},
				},
			}
			ctrl := gomock.NewController(T)
			conn := mock.NewMockGPDBConnection(ctrl)
			defer ctrl.Finish()
			conn.EXPECT().DescribeTable(gomock.Any(), gomock.Any()).Return(nil, nil)
			conn.EXPECT().GetGPDBVersion().Return(&semver.Version{Major: 6}, nil)
			e := NewExternalTableEngineForTest(conn,
				&ExternalTableEngineConfig{},
				nil, nil, nil, nil, nil)
			mapping, err := TestFuncCreateMapping(e, "", nil, output)
			Expect(err).NotTo(HaveOccurred())
			Expect(mapping.IsTargetMapped("a")).To(BeTrue())
			Expect(mapping.IsTargetMapped("b")).To(BeTrue())
			_, isComplexMapping := mapping.(*executor.ComplexMapping)
			Expect(isComplexMapping).To(BeTrue())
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
			source := &shared.CSVSourceDataFormat{}
			output := &shared.ConfigGreenplumOutput{
				Schema: "public",
			}
			jc := &ExternalTableEngineConfig{
				ExtTableConfig: exttable.ExternalTableConfig{
					ErrorLimit: "abc",
				},
				Reuse: true,
			}

			format, err := format.NewSingleFormatContainer(source, kafkaconfig.DataLocationValue)
			Expect(err).To(BeNil())

			conn.EXPECT().GetExtTableInfo(gomock.Any(), gomock.Any()).Return(nil, nil)
			_, err = PrepareExternalTable(context.Background(), conn, "", format, output, jc)
			Expect(err).To(Equal(shared.ErrLimitInvalid))
		})

		It("prepare tables for insert", func() {
			source := &shared.CSVSourceDataFormat{}
			output := &shared.ConfigGreenplumOutput{
				Table:  "tbl_1_column_text",
				Schema: "public",
			}

			format, err := format.NewSingleFormatContainer(source, kafkaconfig.DataLocationValue)
			Expect(err).To(BeNil())
			jc := &ExternalTableEngineConfig{
				ExtTableConfig: exttable.ExternalTableConfig{
					GpfdistAddress: "127.0.0.1",
					Prefix:         "extengine",
					ErrorLimit:     "25",
				},
				Reuse: true,
			}
			schema := "test"
			conn.EXPECT().GetExtTableInfo(schema, gomock.Any()).Return(nil, nil)
			m := &testhelper.RegexMatcher{Re: "CREATE READABLE EXTERNAL TABLE .* LOG ERRORS SEGMENT REJECT LIMIT"}
			conn.EXPECT().Exec(m).Return(nil, nil)
			conn.EXPECT().ExecSQLQuery(gomock.Any()).DoAndReturn(func(s db.SQLQuery) (sql.Result, error) {
				return conn.Exec(s.Construct())
			})
			_, err = PrepareExternalTable(context.Background(), conn, schema, format, output, jc)
			Expect(err).To(BeNil())
		})

		It("prepare tables for insert, NoReuse, with persistent error log support", func() {
			source := &shared.CSVSourceDataFormat{}
			output := &shared.ConfigGreenplumOutput{
				Table:  "tbl_1_column_text",
				Schema: "public",
			}
			format, err := format.NewSingleFormatContainer(source, kafkaconfig.DataLocationValue)
			Expect(err).To(BeNil())
			jc := &ExternalTableEngineConfig{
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
			rm := &testhelper.RegexMatcher{Re: "CREATE READABLE EXTERNAL TABLE .* LOG ERRORS PERSISTENTLY SEGMENT REJECT LIMIT"}
			conn.EXPECT().Exec(rm).Return(nil, nil)
			conn.EXPECT().ExecSQLQuery(gomock.Any()).Times(2).DoAndReturn(func(s db.SQLQuery) (sql.Result, error) {
				return conn.Exec(s.Construct())
			})
			_, err = PrepareExternalTable(context.Background(), conn, "public", format, output, jc)
			Expect(err).To(BeNil())
		})

		It("prepare tables for insert, NoReuse, without persistent error log support", func() {
			source := &shared.CSVSourceDataFormat{}
			output := &shared.ConfigGreenplumOutput{
				Table:  "tbl_1_column_text",
				Schema: "public",
			}
			format, err := format.NewSingleFormatContainer(source, kafkaconfig.DataLocationValue)
			Expect(err).To(BeNil())
			jc := &ExternalTableEngineConfig{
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
			rm := &testhelper.RegexMatcher{Re: "CREATE READABLE EXTERNAL TABLE .* LOG ERRORS SEGMENT REJECT LIMIT"}
			conn.EXPECT().Exec(rm).Return(nil, nil)
			conn.EXPECT().ExecSQLQuery(gomock.Any()).Times(2).DoAndReturn(func(s db.SQLQuery) (sql.Result, error) {
				return conn.Exec(s.Construct())
			})
			_, err = PrepareExternalTable(context.Background(), conn, "public", format, output, jc)
			Expect(err).To(BeNil())
		})

		It("prepare tables for merge", func() {
			source := &shared.CSVSourceDataFormat{}
			output := &shared.ConfigGreenplumOutput{
				Table:         "tbl_1_column_text",
				Schema:        "public",
				Mode:          "merge",
				MatchColumns:  []string{"a", "b"},
				UpdateColumns: []string{"c"},
			}
			format, err := format.NewSingleFormatContainer(source, kafkaconfig.DataLocationValue)
			Expect(err).To(BeNil())
			jc := &ExternalTableEngineConfig{
				ExtTableConfig: exttable.ExternalTableConfig{
					GpfdistAddress: "127.0.0.1",
					Prefix:         "extengine",
					ErrorLimit:     "25",
				},
				Reuse: true,
			}
			schema := "test"
			conn.EXPECT().GetExtTableInfo(schema, gomock.Any()).Return(nil, nil)
			m := &testhelper.RegexMatcher{Re: "CREATE READABLE EXTERNAL TABLE .* LOG ERRORS SEGMENT REJECT LIMIT"}
			conn.EXPECT().Exec(m).Return(nil, nil)
			conn.EXPECT().ExecSQLQuery(gomock.Any()).Times(1).DoAndReturn(func(s db.SQLQuery) (sql.Result, error) {
				return conn.Exec(s.Construct())
			})
			_, err = PrepareExternalTable(context.Background(), conn, schema, format, output, jc)
			Expect(err).To(BeNil())
		})
	})

	Describe("ext engine init", func() {
		var ctrl *gomock.Controller
		var conn *mock.MockGPDBConnection
		BeforeEach(func() {
			ctrl = gomock.NewController(T)
			conn = mock.NewMockGPDBConnection(ctrl)
		})
		AfterEach(func() {
			ctrl.Finish()
		})
		It("get gpdb version failed", func() {
			conn.EXPECT().GetGPDBVersion().Return(nil, fmt.Errorf(""))
			config := &ExternalTableEngineConfig{
				Staging:     true,
				AutoRecover: true,
			}
			e := NewExternalTableEngine(conn, config)
			_, err := TestFuncInitBackupExecutorForRecovery(e, nil, "", nil)
			Expect(err).To(HaveOccurred())
			Expect(e.GetStageTable()).To(Equal(""))
		})
		It("no input and output, describe target table", func() {
			conn.EXPECT().Exec(gomock.Any()).AnyTimes().Return(nil, nil)
			conn.EXPECT().ExecSQLQuery(gomock.Any()).AnyTimes().Return(nil, nil)
			conn.EXPECT().HasPersistentErrorLogSupport().AnyTimes().Return(false, nil)
			conn.EXPECT().GetExtTableInfo(gomock.Any(), gomock.Any()).Return(nil, nil)
			config := &ExternalTableEngineConfig{
				Reuse: true,
			}
			e := NewExternalTableEngine(conn, config)
			cfg := kafkaconfig.ForeignSourceJobConfig{
				Output: &shared.ConfigGreenplumOutput{
					Mode:   "insert",
					Schema: "schema",
					Table:  "test",
				},
			}
			source := &shared.CSVSourceDataFormat{}
			columnType := mock.NewMockColumnType(ctrl)
			columnType.EXPECT().Name().Return("a")
			format, _ := format.NewSingleFormatContainer(source, kafkaconfig.DataLocationValue)
			conn.EXPECT().DescribeTable("schema", "test").Return([]db.ColumnType{columnType}, nil).AnyTimes()
			err := e.Init(&cfg, format)
			Expect(err).To(BeNil())
		})

		It("with mapping, staging, auto recover", func() {
			inputColumns := []shared.Column{
				{Name: "a", Type: "int"},
			}

			outputMapping := []shared.ColumnMap{
				{Name: "c1", Expression: "123"},
			}

			ctrl := gomock.NewController(T)
			conn := mock.NewMockGPDBConnection(ctrl)
			conn.EXPECT().GetGPDBVersion().Return(semver.New("6.0.0"))
			conn.EXPECT().Exec(gomock.Any()).AnyTimes().Return(nil, nil)
			conn.EXPECT().ExecSQLQuery(gomock.Any()).AnyTimes().Return(nil, nil)
			conn.EXPECT().HasPersistentErrorLogSupport().AnyTimes().Return(false, nil)
			conn.EXPECT().GetExtTableInfo(gomock.Any(), gomock.Any()).Return(nil, nil)
			config := &ExternalTableEngineConfig{
				Reuse:       true,
				Staging:     true,
				AutoRecover: true,
			}
			e := NewExternalTableEngine(conn, config)
			cfg := kafkaconfig.ForeignSourceJobConfig{
				Output: &shared.ConfigGreenplumOutput{
					Mode:    "insert",
					Schema:  "schema",
					Table:   "test",
					Mapping: outputMapping,
				},
			}
			source := &shared.CSVSourceDataFormat{
				Columns: inputColumns,
			}
			columnType := mock.NewMockColumnType(ctrl)
			columnType.EXPECT().Name().AnyTimes().Return("a")
			format, _ := format.NewSingleFormatContainer(source, kafkaconfig.DataLocationValue)

			conn.EXPECT().Exec(gomock.Any()).AnyTimes().Return(nil, nil)
			conn.EXPECT().CheckTableExist(gomock.Any(), gomock.Any()).Return(false, nil)
			conn.EXPECT().CheckTableExist(gomock.Any(), gomock.Any()).Return(true, nil)

			colExt := mock.NewMockColumnType(ctrl)
			colExt.EXPECT().Name().AnyTimes().Return("a")
			colExt.EXPECT().Name().AnyTimes().Return("a")
			colDest := mock.NewMockColumnType(ctrl)
			colDest.EXPECT().Name().AnyTimes().Return("c1")

			conn.EXPECT().DescribeTable("schema", gomock.Any()).Return([]db.ColumnType{colDest}, nil).AnyTimes()
			conn.EXPECT().DescribeTable("schema", gomock.Any()).Return([]db.ColumnType{colExt}, nil).AnyTimes()
			conn.EXPECT().DescribeTable("schema", gomock.Any()).Return([]db.ColumnType{colExt}, nil).AnyTimes()
			err := e.Init(&cfg, format)
			Expect(err).To(BeNil())
			Expect(e.GetStageTable()).To(HavePrefix(`"gpsstmp_`))
			Expect(e.GetExtTable()).NotTo(BeNil())
		})

		It("with mapping, staging, auto recover, with previous recover", func() {
			inputColumns := []shared.Column{
				{Name: "a", Type: "int"},
			}

			outputMapping := []shared.ColumnMap{
				{Name: "c1", Expression: "123"},
			}

			ctrl := gomock.NewController(T)
			conn := mock.NewMockGPDBConnection(ctrl)
			conn.EXPECT().GetGPDBVersion().Return(semver.New("6.0.0"))
			conn.EXPECT().Exec(gomock.Any()).AnyTimes().Return(nil, nil)
			conn.EXPECT().ExecSQLQuery(gomock.Any()).AnyTimes().Return(nil, nil)
			conn.EXPECT().HasPersistentErrorLogSupport().AnyTimes().Return(false, nil)
			conn.EXPECT().GetExtTableInfo(gomock.Any(), gomock.Any()).Return(nil, nil)
			config := &ExternalTableEngineConfig{
				Reuse:       true,
				Staging:     true,
				AutoRecover: true,
				ExtTableConfig: exttable.ExternalTableConfig{
					JobKey: "jobkey",
				},
			}
			e := NewExternalTableEngine(conn, config)
			cfg := kafkaconfig.ForeignSourceJobConfig{
				Output: &shared.ConfigGreenplumOutput{
					Mode:    "insert",
					Schema:  "schema",
					Table:   "test",
					Mapping: outputMapping,
				},
			}
			source := &shared.CSVSourceDataFormat{
				Columns: inputColumns,
			}
			columnType := mock.NewMockColumnType(ctrl)
			columnType.EXPECT().Name().AnyTimes().Return("a")
			format, _ := format.NewSingleFormatContainer(source, kafkaconfig.DataLocationValue)

			conn.EXPECT().Exec(gomock.Any()).AnyTimes().Return(nil, nil)
			conn.EXPECT().CheckTableExist("schema", "gpssbackup_86db1b565a5a281f31e400dd129f2867").Return(false, nil)
			conn.EXPECT().CheckTableExist("schema", "gpssbackup_86db1b565a5a281f31e400dd129f2867").Return(true, nil)

			colExt := mock.NewMockColumnType(ctrl)
			colExt.EXPECT().Name().Return("a").AnyTimes()
			colDest := mock.NewMockColumnType(ctrl)
			colDest.EXPECT().Name().AnyTimes().Return("gpss_expression_error")

			conn.EXPECT().DescribeTable("schema", "gpssbackup_86db1b565a5a281f31e400dd129f2867").Return([]db.ColumnType{colDest}, nil).AnyTimes()
			conn.EXPECT().DescribeTable("schema", gomock.Any()).Return([]db.ColumnType{colExt}, nil).AnyTimes()
			err := e.Init(&cfg, format)
			Expect(err).To(BeNil())
		})

		It("with mapping, staging only, with previous auto recover", func() {
			inputColumns := []shared.Column{
				{Name: "a", Type: "int"},
			}

			outputMapping := []shared.ColumnMap{
				{Name: "c1", Expression: "123"},
			}

			ctrl := gomock.NewController(T)
			conn := mock.NewMockGPDBConnection(ctrl)
			conn.EXPECT().GetGPDBVersion().AnyTimes().Return(semver.New("6.0.0"))
			conn.EXPECT().Exec(gomock.Any()).AnyTimes().Return(nil, nil)
			conn.EXPECT().ExecSQLQuery(gomock.Any()).AnyTimes().Return(nil, nil)
			conn.EXPECT().HasPersistentErrorLogSupport().AnyTimes().Return(false, nil)
			conn.EXPECT().GetExtTableInfo(gomock.Any(), gomock.Any()).Return(nil, nil)
			config := &ExternalTableEngineConfig{
				Reuse:   true,
				Staging: true,
				ExtTableConfig: exttable.ExternalTableConfig{
					JobKey: "jobkey",
				},
			}
			e := NewExternalTableEngine(conn, config)
			cfg := kafkaconfig.ForeignSourceJobConfig{
				Output: &shared.ConfigGreenplumOutput{
					Mode:    "insert",
					Schema:  "schema",
					Table:   "test",
					Mapping: outputMapping,
				},
			}
			source := &shared.CSVSourceDataFormat{
				Columns: inputColumns,
			}
			columnType := mock.NewMockColumnType(ctrl)
			columnType.EXPECT().Name().AnyTimes().Return("a")
			format, _ := format.NewSingleFormatContainer(source, kafkaconfig.DataLocationValue)

			conn.EXPECT().Exec(gomock.Any()).AnyTimes().Return(nil, nil)
			conn.EXPECT().CheckTableExist("schema", "gpssbackup_86db1b565a5a281f31e400dd129f2867").Return(true, nil)

			colExt := mock.NewMockColumnType(ctrl)
			colExt.EXPECT().Name().AnyTimes().Return("a")
			colDest := mock.NewMockColumnType(ctrl)
			colDest.EXPECT().Name().AnyTimes().Return("gpss_expression_error")

			conn.EXPECT().DescribeTable("schema", gomock.Any()).Return([]db.ColumnType{colDest}, nil).AnyTimes()
			err := e.Init(&cfg, format)
			Expect(err.Error()).To(Equal(ErrRecoverDisabled))
		})
	})

	Describe("ext engine check", func() {
		var ctrl *gomock.Controller
		testErr := fmt.Errorf("test")
		BeforeEach(func() {
			ctrl = gomock.NewController(T)
		})
		AfterEach(func() {
			ctrl.Finish()
		})

		It("no staging, success", func() {
			conn := mock.NewMockGPDBConnection(ctrl)
			conn.EXPECT().GetGpfmtVersion().Return("None", nil)
			conn.EXPECT().GetDataflowVersion().Return("None", nil)
			ex := mock.NewMockExecutor(ctrl)
			ex.EXPECT().Check(conn).Return(nil)
			e := NewExternalTableEngineForTest(conn,
				&ExternalTableEngineConfig{},
				ex, nil, nil, nil, nil)
			err := e.ResetExecs([]string{})
			Expect(err).To(BeNil())
			Expect(e.Check()).To(BeNil())
		})

		It("no staging, error", func() {
			conn := mock.NewMockGPDBConnection(ctrl)
			conn.EXPECT().GetGpfmtVersion().Return("None", nil)
			conn.EXPECT().GetDataflowVersion().Return("None", nil)
			ex := mock.NewMockExecutor(ctrl)
			ex.EXPECT().Check(conn).Return(testErr)
			e := NewExternalTableEngineForTest(conn,
				&ExternalTableEngineConfig{},
				ex, nil, nil, nil, nil)
			err := e.ResetExecs([]string{})
			Expect(err).To(BeNil())
			Expect(e.Check()).To(Equal(testErr))
		})

		It("staging, success", func() {
			conn := mock.NewMockGPDBConnection(ctrl)
			conn.EXPECT().GetGpfmtVersion().Return("None", nil)
			conn.EXPECT().GetDataflowVersion().Return("None", nil)
			ex := mock.NewMockExecutor(ctrl)
			ex.EXPECT().Check(conn).Return(nil)

			stage := mock.NewMockExecutor(ctrl)
			stage.EXPECT().Check(conn).Return(nil)

			backup := mock.NewMockExecutor(ctrl)
			backup.EXPECT().Check(conn).Return(nil)
			e := NewExternalTableEngineForTest(conn,
				&ExternalTableEngineConfig{
					Staging: true,
				},
				ex, stage, backup, nil, nil)
			err := e.ResetExecs([]string{})
			Expect(err).To(BeNil())
			Expect(e.Check()).To(BeNil())
		})

		It("staging, error", func() {
			conn := mock.NewMockGPDBConnection(ctrl)
			conn.EXPECT().GetGpfmtVersion().Return("None", nil)
			conn.EXPECT().GetDataflowVersion().Return("None", nil)
			ex := mock.NewMockExecutor(ctrl)
			ex.EXPECT().Check(conn).Return(nil)

			stage := mock.NewMockExecutor(ctrl)
			stage.EXPECT().Check(conn).Return(nil)

			backup := mock.NewMockExecutor(ctrl)
			backup.EXPECT().Check(conn).Return(testErr)
			e := NewExternalTableEngineForTest(conn,
				&ExternalTableEngineConfig{
					Staging: true,
				},
				ex, stage, backup, nil, nil)
			err := e.ResetExecs([]string{})
			Expect(err).To(BeNil())
			Expect(e.Check()).To(Equal(testErr))
		})

		It("auto recover, success", func() {
			conn := mock.NewMockGPDBConnection(ctrl)
			conn.EXPECT().GetGpfmtVersion().Return("None", nil)
			conn.EXPECT().GetDataflowVersion().Return("None", nil)
			ex := mock.NewMockExecutor(ctrl)
			ex.EXPECT().Check(conn).Return(nil)

			stage := mock.NewMockExecutor(ctrl)
			stage.EXPECT().Check(conn).Return(nil)

			backup := mock.NewMockExecutor(ctrl)
			backup.EXPECT().Check(conn).Return(nil)

			tempStage := mock.NewMockExecutor(ctrl)
			tempStage.EXPECT().Check(conn).Return(nil)
			recover := mock.NewMockExecutor(ctrl)
			recover.EXPECT().Check(conn).Return(nil)
			tempTruncate := mock.NewMockExecutor(ctrl)
			tempTruncate.EXPECT().Check(conn).Return(nil)
			re := NewRecoveryExecutorForTest(tempStage, recover, tempTruncate)
			e := NewExternalTableEngineForTest(conn,
				&ExternalTableEngineConfig{
					Staging:     true,
					AutoRecover: true,
				},
				ex, stage, backup, nil, re)
			err := e.ResetExecs([]string{})
			Expect(err).To(BeNil())
			Expect(e.Check()).To(BeNil())
		})

		It("auto recover, error", func() {
			conn := mock.NewMockGPDBConnection(ctrl)
			conn.EXPECT().GetGpfmtVersion().Return("None", nil)
			conn.EXPECT().GetDataflowVersion().Return("None", nil)
			ex := mock.NewMockExecutor(ctrl)
			ex.EXPECT().Check(conn).Return(nil)

			stage := mock.NewMockExecutor(ctrl)
			stage.EXPECT().Check(conn).Return(nil)

			backup := mock.NewMockExecutor(ctrl)
			backup.EXPECT().Check(conn).Return(nil)

			tempStage := mock.NewMockExecutor(ctrl)
			tempStage.EXPECT().Check(conn).Return(nil)
			recover := mock.NewMockExecutor(ctrl)
			recover.EXPECT().Check(conn).Return(testErr)
			tempTruncate := mock.NewMockExecutor(ctrl)
			re := NewRecoveryExecutorForTest(tempStage, recover, tempTruncate)
			e := NewExternalTableEngineForTest(conn,
				&ExternalTableEngineConfig{
					Staging:     true,
					AutoRecover: true,
				},
				ex, stage, backup, nil, re)
			err := e.ResetExecs([]string{})
			Expect(err).To(BeNil())
			Expect(e.Check()).To(Equal(testErr))
		})
	})

	Describe("ext engine execute", func() {
		var ctrl *gomock.Controller
		testErr := fmt.Errorf("test")
		BeforeEach(func() {
			ctrl = gomock.NewController(T)
		})
		AfterEach(func() {
			ctrl.Finish()
		})
		r0 := &dummyResult{
			affected: 0,
		}
		r := &dummyResult{
			affected: rand.Int63(),
		}

		It("no staging, success", func() {
			conn := mock.NewMockGPDBConnection(ctrl)
			ex := mock.NewMockExecutor(ctrl)
			ex.EXPECT().Exec(conn).Return(r, nil)
			e := NewExternalTableEngineForTest(conn,
				&ExternalTableEngineConfig{},
				ex, nil, nil, nil, nil)
			err := e.ResetExecs([]string{})
			Expect(err).To(BeNil())
			result, err := e.Execute()
			Expect(result[TestTargetTable]).To(Equal(r.affected))
			Expect(err).To(BeNil())
		})

		It("no staging, success with reset special table", func() {
			conn := mock.NewMockGPDBConnection(ctrl)
			ex := mock.NewMockExecutor(ctrl)
			ex.EXPECT().Exec(conn).Return(r, nil)
			e := NewExternalTableEngineForTest(conn,
				&ExternalTableEngineConfig{},
				ex, nil, nil, nil, nil)
			err := e.ResetExecs([]string{"test_table"})
			Expect(err).To(BeNil())
			result, err := e.Execute()
			Expect(result[TestTargetTable]).To(Equal(r.affected))
			Expect(err).To(BeNil())
		})

		It("no staging, error", func() {
			conn := mock.NewMockGPDBConnection(ctrl)
			ex := mock.NewMockExecutor(ctrl)
			ex.EXPECT().Exec(conn).Return(nil, testErr)
			e := NewExternalTableEngineForTest(conn,
				&ExternalTableEngineConfig{},
				ex, nil, nil, nil, nil)
			err := e.ResetExecs([]string{})
			Expect(err).To(BeNil())
			result, err := e.Execute()
			Expect(len(result)).To(Equal(0))
			Expect(err).To(Equal(testErr))
		})

		It("staging, success", func() {
			conn := mock.NewMockGPDBConnection(ctrl)
			conn.EXPECT().Exec(gomock.Any()).AnyTimes().Return(nil, nil)
			conn.EXPECT().ExecSQLQuery(gomock.Any()).AnyTimes().Return(nil, nil)
			ex := mock.NewMockExecutor(ctrl)
			ex.EXPECT().Exec(conn).Return(r, nil)

			stage := mock.NewMockExecutor(ctrl)
			stage.EXPECT().Exec(conn).Return(r0, nil)

			backup := mock.NewMockExecutor(ctrl)
			truncate := mock.NewMockExecutor(ctrl)
			truncate.EXPECT().Exec(conn).Return(r0, nil)
			e := NewExternalTableEngineForTest(conn,
				&ExternalTableEngineConfig{
					Staging: true,
				},
				ex, stage, backup, truncate, nil)
			err := e.ResetExecs([]string{})
			Expect(err).To(BeNil())
			result, err := e.Execute()
			Expect(result[TestTargetTable]).To(Equal(int64(r.affected)))
			Expect(err).To(BeNil())
		})

		It("staging, error", func() {
			conn := mock.NewMockGPDBConnection(ctrl)
			conn.EXPECT().Exec(gomock.Any()).AnyTimes().Return(nil, nil)
			conn.EXPECT().ExecSQLQuery(gomock.Any()).AnyTimes().Return(nil, nil)
			ex := mock.NewMockExecutor(ctrl)
			ex.EXPECT().Exec(conn).Return(nil, &pq.Error{})

			stage := mock.NewMockExecutor(ctrl)
			stage.EXPECT().Exec(conn).Return(r0, nil)

			backup := mock.NewMockExecutor(ctrl)
			backup.EXPECT().Exec(conn).Return(r0, nil)

			truncate := mock.NewMockExecutor(ctrl)
			truncate.EXPECT().Exec(conn).Return(r0, nil)
			e := NewExternalTableEngineForTest(conn,
				&ExternalTableEngineConfig{
					Staging: true,
				},
				ex, stage, backup, truncate, nil)
			err := e.ResetExecs([]string{})
			Expect(err).To(BeNil())
			result, err := e.Execute()
			Expect(len(result)).To(Equal(0))
			_, ok := err.(*LogicalErrorRedirected)
			Expect(ok).To(BeTrue())
		})

		It("auto recover, success", func() {
			conn := mock.NewMockGPDBConnection(ctrl)
			conn.EXPECT().Exec(gomock.Any()).AnyTimes().Return(nil, nil)
			conn.EXPECT().ExecSQLQuery(gomock.Any()).AnyTimes().Return(nil, nil)
			ex := mock.NewMockExecutor(ctrl)
			ex.EXPECT().Exec(conn).Return(nil, &pq.Error{})
			ex.EXPECT().Exec(conn).Return(r, nil)

			stage := mock.NewMockExecutor(ctrl)
			stage.EXPECT().Exec(conn).Return(r0, nil)

			backup := mock.NewMockExecutor(ctrl)
			backup.EXPECT().Exec(conn).Return(r0, nil)

			truncate := mock.NewMockExecutor(ctrl)
			truncate.EXPECT().Exec(conn).Return(r0, nil)

			recover := mock.NewMockExecutor(ctrl)
			recover.EXPECT().Exec(conn).Return(r, nil)

			tempStage := mock.NewMockExecutor(ctrl)
			tempStage.EXPECT().Exec(conn).Return(r0, nil)
			tempTruncate := mock.NewMockExecutor(ctrl)
			tempTruncate.EXPECT().Exec(conn).Return(r0, nil)
			re := NewRecoveryExecutorForTest(tempStage, recover, tempTruncate)
			e := NewExternalTableEngineForTest(conn,
				&ExternalTableEngineConfig{
					Staging:     true,
					AutoRecover: true,
				},
				ex, stage, backup, truncate, re)
			err := e.ResetExecs([]string{})
			Expect(err).To(BeNil())
			result, err := e.Execute()
			Expect(result[TestTargetTable]).To(Equal(int64(r.affected)))
			_, ok := err.(*LogicalErrorRedirected)
			Expect(ok).To(BeTrue())
		})

		It("auto recover, error", func() {
			conn := mock.NewMockGPDBConnection(ctrl)
			conn.EXPECT().Exec(gomock.Any()).AnyTimes().Return(nil, nil)
			conn.EXPECT().ExecSQLQuery(gomock.Any()).AnyTimes().Return(nil, nil)
			ex := mock.NewMockExecutor(ctrl)
			ex.EXPECT().Exec(conn).Return(nil, &pq.Error{})
			ex.EXPECT().Exec(conn).Return(nil, testErr)

			stage := mock.NewMockExecutor(ctrl)
			stage.EXPECT().Exec(conn).Return(r0, nil)

			backup := mock.NewMockExecutor(ctrl)
			backup.EXPECT().Exec(conn).Return(r0, nil)

			recover := mock.NewMockExecutor(ctrl)
			recover.EXPECT().Exec(conn).Return(r, nil)
			tempStage := mock.NewMockExecutor(ctrl)
			tempStage.EXPECT().Exec(conn).Return(r0, nil)
			tempTruncate := mock.NewMockExecutor(ctrl)
			tempTruncate.EXPECT().Exec(conn).Return(r0, nil)
			re := NewRecoveryExecutorForTest(tempStage, recover, tempTruncate)
			truncate := mock.NewMockExecutor(ctrl)
			truncate.EXPECT().Exec(conn).Return(r0, nil)
			e := NewExternalTableEngineForTest(conn,
				&ExternalTableEngineConfig{
					Staging:     true,
					AutoRecover: true,
				},
				ex, stage, backup, truncate, re)
			err := e.ResetExecs([]string{})
			Expect(err).To(BeNil())
			result, err := e.Execute()
			Expect(len(result)).To(Equal(0))
			Expect(err.Error()).To(ContainSubstring(testErr.Error()))
		})
	})

	Describe("Check extension version test", func() {
		var ctrl *gomock.Controller
		var conn *mock.MockGPDBConnection

		BeforeEach(func() {
			ctrl = gomock.NewController(T)
			conn = mock.NewMockGPDBConnection(ctrl)
		})

		AfterEach(func() {
			version.Version = "None"
			ctrl.Finish()
		})

		It("Extension too old, doesn't have gpfmt_version()", func() {
			conn.EXPECT().GetGpfmtVersion().Return("", fmt.Errorf("Unknown UDF gpfmt_version"))
			config := &ExternalTableEngineConfig{}
			e := NewExternalTableEngine(conn, config)
			err := e.Check()
			Expect(err).To(MatchError(ContainSubstring(ErrMsgGpfmtTooOld)))

		})

		It("Mismatched extension version string", func() {
			illVer := "420.38.65"
			conn.EXPECT().GetGpfmtVersion().Return(illVer, nil)
			conn.EXPECT().GetDataflowVersion().Return(illVer, nil)
			config := &ExternalTableEngineConfig{}
			e := NewExternalTableEngine(conn, config)
			version.Version = "999.99.9"
			err := e.Check()
			Expect(err).To(MatchError(ContainSubstring(fmt.Sprintf(ErrMsgGpfmtVersionNotMatch, version.GetBuildTag(), illVer))))
		})

		It("Dataflow Extension too old, doesn't have dataflow_version()", func() {
			conn.EXPECT().GetGpfmtVersion().Return("None", nil)
			conn.EXPECT().GetDataflowVersion().Return("", fmt.Errorf("Unknown UDF gpfmt_version"))
			config := &ExternalTableEngineConfig{}
			e := NewExternalTableEngine(conn, config)
			version.Version = "999.99.9"
			err := e.Check()
			Expect(err).To(MatchError(ContainSubstring(ErrMsgGpdfTooOld)))

		})

		It("Dataflow Mismatched extension version string", func() {
			illVer := "420.38.65"
			conn.EXPECT().GetGpfmtVersion().Return("999.99.9", nil)
			conn.EXPECT().GetDataflowVersion().Return(illVer, nil)
			config := &ExternalTableEngineConfig{}
			e := NewExternalTableEngine(conn, config)
			version.Version = "999.99.9"
			err := e.Check()
			Expect(err).To(MatchError(ContainSubstring(fmt.Sprintf(ErrMsgGpdfVersionNotMatch, version.GetBuildTag(), illVer))))
		})

		It("Dataflow GPSS Mismatched extension version string", func() {
			illVer := "420.38.65"
			version.Version = "999.99.9"
			conn.EXPECT().GetGpfmtVersion().Return(version.GetBuildTag(), nil)
			conn.EXPECT().GetDataflowVersion().Return(illVer, nil)
			config := &ExternalTableEngineConfig{}
			e := NewExternalTableEngine(conn, config)
			err := e.Check()
			Expect(err).To(MatchError(ContainSubstring(fmt.Sprintf(ErrMsgGpdfVersionNotMatch, version.GetBuildTag(), illVer))))
		})

		It("GPSS and extensions have same major and minor version(extension is older)", func() {
			extensionVersion := "1.10.8"
			version.Version = "1.10.11"
			conn.EXPECT().GetGpfmtVersion().Return(extensionVersion, nil)
			conn.EXPECT().GetDataflowVersion().Return(extensionVersion, nil)
			config := &ExternalTableEngineConfig{}
			e := NewExternalTableEngine(conn, config)
			err := e.Check()
			Expect(err).NotTo(HaveOccurred())
		})

		It("GPSS and extensions have same major and minor version(extension is newer)", func() {
			extensionVersion := "1.10.11"
			version.Version = "1.10.8"
			conn.EXPECT().GetGpfmtVersion().Return(extensionVersion, nil)
			conn.EXPECT().GetDataflowVersion().Return(extensionVersion, nil)
			config := &ExternalTableEngineConfig{}
			e := NewExternalTableEngine(conn, config)
			err := e.Check()
			Expect(err).NotTo(HaveOccurred())
		})

		It("GPSS and extensions have different major and minor version(extension is older)", func() {
			extensionVersion := "1.9.11"
			version.Version = "1.10.0"
			conn.EXPECT().GetGpfmtVersion().Return(extensionVersion, nil)
			conn.EXPECT().GetDataflowVersion().Return(extensionVersion, nil)
			config := &ExternalTableEngineConfig{}
			e := NewExternalTableEngine(conn, config)
			err := e.Check()
			Expect(err).To(MatchError(ContainSubstring(fmt.Sprintf(ErrMsgGpfmtVersionNotMatch, version.GetBuildTag(), extensionVersion))))
		})

		It("GPSS and extensions have different major and minor version(extension is newer)", func() {
			extensionVersion := "1.10.0"
			version.Version = "1.9.11"
			conn.EXPECT().GetGpfmtVersion().Return(extensionVersion, nil)
			conn.EXPECT().GetDataflowVersion().Return(extensionVersion, nil)
			config := &ExternalTableEngineConfig{}
			e := NewExternalTableEngine(conn, config)
			err := e.Check()
			Expect(err).NotTo(HaveOccurred())
		})
	})

	Describe("backup tool test", func() {
		var ctrl *gomock.Controller
		var tableColumns []db.ColumnType

		BeforeEach(func() {
			ctrl = gomock.NewController(T)
		})
		AfterEach(func() {
			ctrl.Finish()
		})
		r := &dummyResult{
			affected: rand.Int63(),
		}

		It("alter timestamp column", func() {
			conn := mock.NewMockGPDBConnection(ctrl)
			conn.EXPECT().ExecSQLQuery(gomock.Any()).Return(r, nil)
			e := NewExternalTableEngineForTest(conn,
				&ExternalTableEngineConfig{},
				nil, nil, nil, nil, nil)

			backupTable := db.NewTableExpression("public", "testtable")
			columns := []string{"data", TimestampColumn}
			sql, err := TestFuncAddTimeStampColumn(e, columns, backupTable)
			Expect(err).To(BeNil())
			Expect(sql).To(Equal(""))

			columns = []string{"data"}
			sql, err = TestFuncAddTimeStampColumn(e, columns, backupTable)
			Expect(err).To(BeNil())
			result := fmt.Sprintf("ALTER TABLE \"public\".\"testtable\" ADD COLUMN %s text", TimestampColumn)
			Expect(sql).To(Equal(result))
		})

		It("mapping timestamp column", func() {

			col1 := mock.NewMockColumnType(ctrl)
			col1.EXPECT().Name().Return("c1")
			col2 := mock.NewMockColumnType(ctrl)
			col2.EXPECT().Name().Return("c2")

			tableColumns = []db.ColumnType{col1, col2}

			conn := mock.NewMockGPDBConnection(ctrl)
			conn.EXPECT().DescribeTable(gomock.Any(), gomock.Any()).Return(tableColumns, nil)
			e := NewExternalTableEngineForTest(conn,
				&ExternalTableEngineConfig{},
				nil, nil, nil, nil, nil)

			mapping := TestFuncMappingColumnForBackup(e, "public", "testtable")
			simple := mapping.(*executor.SimpleExpressionMapping)

			Expect(simple.GetMapping()[TimestampColumn]).To(Equal("now()"))
			Expect(simple.GetMapping()["c1"]).To(Equal("c1"))
			Expect(simple.GetMapping()["c2"]).To(Equal("c2"))
		})

		It("find timestamp column", func() {

			col1 := mock.NewMockColumnType(ctrl)
			col1.EXPECT().Name().Return("c1").AnyTimes()
			col2 := mock.NewMockColumnType(ctrl)
			col2.EXPECT().Name().Return("c2").AnyTimes()

			col3 := mock.NewMockColumnType(ctrl)
			col3.EXPECT().Name().Return(TimestampColumn).Times(1)

			NoTime := []db.ColumnType{col1, col2}
			Time := []db.ColumnType{col1, col2, col3}

			conn := mock.NewMockGPDBConnection(ctrl)
			conn.EXPECT().DescribeTable("public", "testtable").Return(NoTime, nil)
			conn.EXPECT().DescribeTable("public", "table").Return(Time, nil)
			e := NewExternalTableEngineForTest(conn,
				&ExternalTableEngineConfig{},
				nil, nil, nil, nil, nil)
			e.SetExternalTableForTest(&exttable.GpfdistExtTable{Desc: &exttable.GpfdistExtTableDesc{DestSchema: "public"}})

			found := TestFuncFindColumn(e, "testtable", TimestampColumn)
			Expect(found).To(Equal(false))

			found = TestFuncFindColumn(e, "table", TimestampColumn)
			Expect(found).To(Equal(true))
		})

		It("alter timestamp column", func() {

			backupTable := db.NewTableExpression("public", "testtable")

			conn := mock.NewMockGPDBConnection(ctrl)
			conn.EXPECT().ExecSQLQuery(gomock.Any()).Return(nil, nil)
			e := NewExternalTableEngineForTest(conn,
				&ExternalTableEngineConfig{},
				nil, nil, nil, nil, nil)

			sql, err := TestFuncAlterTimestampColumn(e, backupTable)
			Expect(err).To(BeNil())
			Expect(sql).To(Equal("ALTER TABLE \"public\".\"testtable\" ADD COLUMN gpss_save_timestamp text"))
		})
	})

	Describe("get reject", func() {
		var ctrl *gomock.Controller
		BeforeEach(func() {
			ctrl = gomock.NewController(T)
		})
		AfterEach(func() {
			ctrl.Finish()
		})
		It("success", func() {
			conn := mock.NewMockGPDBConnection(ctrl)
			conn.EXPECT().Exec(gomock.Any()).AnyTimes().Return(nil, nil)
			conn.EXPECT().Get(gomock.Any(), gomock.Any()).AnyTimes().Return(nil)
			ext := &exttable.GpfdistExtTable{PersistentLog: false}
			e := NewExternalTableEngineForTest(conn,
				&ExternalTableEngineConfig{
					Staging:     true,
					AutoRecover: true,
				},
				nil, nil, nil, nil, nil)
			e.SetExternalTableForTest(ext)
			_, err := e.GetRejected("", "")
			Expect(err).NotTo(HaveOccurred())
		})
	})

	Describe("Test GetErrorLogSQL", func() {
		engine := &ExternalTableEngine{}
		externalTable := &exttable.GpfdistExtTable{}
		externalTableName := "ext_test"
		externalTable.QuotedTableName = externalTableName
		engine.SetExternalTable(externalTable)

		standSQL := fmt.Sprintf(`SELECT cmdtime, errmsg, COALESCE(rawdata, encode(rawbytes, 'escape')) AS rawdata FROM gp_read_error_log('%s')`, externalTableName)
		standSQLPersitent := fmt.Sprintf(`SELECT cmdtime, errmsg, COALESCE(rawdata, encode(rawbytes, 'escape')) AS rawdata FROM gp_read_persistent_error_log('%s')`, externalTableName)
		It("Both startTime and endTime are empty", func() {
			externalTable.PersistentLog = false
			sql := engine.GetErrorLogSQL("", "")
			result := standSQL
			Expect(sql).To(Equal(result))

			externalTable.PersistentLog = true
			sql = engine.GetErrorLogSQL("", "")
			result = standSQLPersitent
			Expect(sql).To(Equal(result))
		})
		It("startTime is valid and endTime is empty", func() {
			externalTable.PersistentLog = false
			sql := engine.GetErrorLogSQL("2019-08-30 09:36:27.042858+00", "")
			result := standSQL + " WHERE cmdtime >= '2019-08-30 09:36:27.042858+00'"
			Expect(sql).To(Equal(result))

			externalTable.PersistentLog = true
			sql = engine.GetErrorLogSQL("2019-08-30 09:36:27.042858+00", "")
			result = standSQLPersitent + " WHERE cmdtime >= '2019-08-30 09:36:27.042858+00'"
			Expect(sql).To(Equal(result))
		})
		It("startTime is empty and endTime is valid", func() {
			externalTable.PersistentLog = false
			sql := engine.GetErrorLogSQL("", "2019-08-30 10:36:27.042858+00")
			result := standSQL
			Expect(sql).To(Equal(result))

			externalTable.PersistentLog = true
			sql = engine.GetErrorLogSQL("", "2019-08-30 10:36:27.042858+00")
			result = standSQLPersitent
			Expect(sql).To(Equal(result))
		})
		It("Both startTime and endTime are valid", func() {
			externalTable.PersistentLog = false
			sql := engine.GetErrorLogSQL("2019-08-30 09:36:27.042858+00", "2019-08-30 10:36:27.042858+00")
			result := standSQL + " WHERE cmdtime >= '2019-08-30 09:36:27.042858+00' AND cmdtime <= '2019-08-30 10:36:27.042858+00'"
			Expect(sql).To(Equal(result))

			externalTable.PersistentLog = true
			sql = engine.GetErrorLogSQL("2019-08-30 09:36:27.042858+00", "2019-08-30 10:36:27.042858+00")
			result = standSQLPersitent + " WHERE cmdtime >= '2019-08-30 09:36:27.042858+00' AND cmdtime <= '2019-08-30 10:36:27.042858+00'"
			Expect(sql).To(Equal(result))
		})
	})
})

type dummyResult struct {
	affected int64
}

func (dr *dummyResult) LastInsertId() (int64, error) {
	return 0, nil
}

func (dr *dummyResult) RowsAffected() (int64, error) {
	return dr.affected, nil
}
