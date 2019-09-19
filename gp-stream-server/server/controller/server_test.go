package controller

import (
	"encoding/binary"
	"fmt"
	"reflect"
	"strings"
	"time"

	"github.com/pivotal/gp-stream-server/utils/flow"

	"github.com/pivotal/gp-stream-server/utils/gpfdist"

	"github.com/pivotal/gp-stream-server/utils/testhelper"

	gomock "github.com/golang/mock/gomock"

	protobuf "github.com/golang/protobuf/ptypes/empty"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/bouk/monkey"

	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
	"github.com/pivotal/gp-stream-server/utils/db"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	. "github.com/pivotal/gp-stream-server/utils/exttable"
	"golang.org/x/net/context"
)

var _ = Describe("Server API test suite", func() {
	var (
		ctrl                   *gomock.Controller
		mockSessionManager     *MockSessionManager
		mockConn               *db.MockGPDBConnection
		mockCheckRequestHelper *MockCheckRequestHelper
		mockServer             *gpfdist.MockServer
		testGpssServer         *GpssServer
	)

	BeforeSuite(func() {
		testhelper.SetupTestLogger()
	})

	BeforeEach(func() {
		ctrl = gomock.NewController(T)
		mockSessionManager = NewMockSessionManager(ctrl)
		mockConn = db.NewMockGPDBConnection(ctrl)
		mockCheckRequestHelper = NewMockCheckRequestHelper(ctrl)
		mockServer = gpfdist.NewMockServer(ctrl)

		testGpssServer = NewGpssServer()
		testGpssServer.helper = mockCheckRequestHelper
		testGpssServer.manager = mockSessionManager
		testGpssServer.gpfdistServer = mockServer
		testGpssServer.ReuseTables = true
	})

	AfterEach(func() {
		ctrl.Finish()
		monkey.UnpatchAll()
	})

	Describe("Connect test suite", func() {
		Context("Connect Succeed", func() {
			It("Should return an session object with positive id", func() {
				request := &api.ConnectRequest{
					Username: "user",
					Password: "pass",
					Host:     "host",
					DB:       "db",
					Port:     5432,
				}
				mockSessionManager.EXPECT().NewSession("db", "user", "pass", "host", 5432).Return("session1", nil)
				sess, err := testGpssServer.Connect(context.Background(), request)
				Expect(err).Should(BeNil())
				Expect(sess).ShouldNot(BeNil())
				Expect(sess.GetID()).ShouldNot(BeEmpty())
				Expect(sess.GetID()).Should(BeEquivalentTo("session1"))
			})
			It("Different request should return different session id", func() {
				request := &api.ConnectRequest{
					Username: "user",
					Password: "pass",
					Host:     "host",
					DB:       "db",
					Port:     5432,
				}

				mockSessionManager.EXPECT().NewSession("db", "user", "pass", "host", 5432).Return("session1", nil)
				mockSessionManager.EXPECT().NewSession("db", "user", "pass", "host", 5432).Return("session2", nil)
				sess, err := testGpssServer.Connect(context.Background(), request)
				sess2, err2 := testGpssServer.Connect(context.Background(), request)
				Expect(err).Should(BeNil())
				Expect(sess.GetID()).ShouldNot(BeEmpty())
				Expect(sess.GetID()).Should(BeEquivalentTo("session1"))
				Expect(err2).Should(BeNil())
				Expect(sess2.GetID()).ShouldNot(BeEmpty())
				Expect(sess2.GetID()).Should(BeEquivalentTo("session2"))
			})
		})

		Context("Connect Failed", func() {
			It("NewSession Failed", func() {
				mockSessionManager.EXPECT().NewSession("", "", "", "", 0).Return("", fmt.Errorf("new session failed"))

				request := &api.ConnectRequest{}
				sess, err := testGpssServer.Connect(context.Background(), request)
				Expect(sess).Should(BeNil())
				Expect(err).ShouldNot(BeNil())
				Expect(err).Should(BeEquivalentTo(status.Error(codes.Internal, "new session failed")))
			})
		})
	})

	Describe("Disconnect test suite", func() {
		It("invoke Disconnect function once success", func() {
			mockSessionManager.EXPECT().DelSession("sessionid").Return(nil)
			sess := &api.Session{ID: "sessionid"}
			empty, err := testGpssServer.Disconnect(context.Background(), sess)
			Expect(empty).ShouldNot(BeNil())
			Expect(empty).Should(Equal(&protobuf.Empty{}))
			Expect(err).Should(BeNil())
		})

		It("failed invoke Disconnect function once due to no session exist", func() {
			mockSessionManager.EXPECT().DelSession("sessionid").Return(fmt.Errorf("del session failed"))
			sess := &api.Session{ID: "sessionid"}
			empty, err := testGpssServer.Disconnect(context.Background(), sess)
			Expect(empty).ShouldNot(BeNil())
			Expect(empty).Should(Equal(&protobuf.Empty{}))
			Expect(err).Should(BeEquivalentTo(status.Error(codes.Internal, "del session failed")))
		})
	})

	Describe("List schema test suite", func() {
		Context("ListSchema", func() {
			It("ListSchema should fail if CheckListSchemaRequest failed", func() {
				mockCheckRequestHelper.EXPECT().CheckListSchemaRequest(gomock.Any()).Return(fmt.Errorf("failed"))
				req := api.ListSchemaRequest{}
				_, err := testGpssServer.ListSchema(context.Background(), &req)
				Expect(err).Should(Equal(status.Error(codes.InvalidArgument, "failed")))
			})

			It("ListSchema should fail if GetSession failed", func() {
				mockCheckRequestHelper.EXPECT().CheckListSchemaRequest(gomock.Any()).Return(nil)
				mockSessionManager.EXPECT().GetSession("sessionid").Return(nil, false)
				req := api.ListSchemaRequest{}
				req.Session = &api.Session{ID: "sessionid"}
				_, err := testGpssServer.ListSchema(context.Background(), &req)
				Expect(err).Should(Equal(status.Error(codes.Internal, "session not exists: sessionid")))
			})

			It("ListSchema should fail if db ListSchema failed", func() {
				mockCheckRequestHelper.EXPECT().CheckListSchemaRequest(gomock.Any()).Return(nil)
				mockSessionManager.EXPECT().GetSession("sessionid").Return(&Session{conn: mockConn}, true)
				req := api.ListSchemaRequest{}
				req.Session = &api.Session{ID: "sessionid"}
				mockConn.EXPECT().ListSchema().Return(nil, fmt.Errorf("failed"))
				_, err := testGpssServer.ListSchema(context.Background(), &req)
				Expect(err).Should(Equal(status.Error(codes.Internal, "failed")))
			})

			It("ListSchema should return empty result if the database has no schema", func() {
				mockCheckRequestHelper.EXPECT().CheckListSchemaRequest(gomock.Any()).Return(nil)
				mockSessionManager.EXPECT().GetSession("sessionid").Return(&Session{conn: mockConn}, true)
				mockConn.EXPECT().ListSchema().Return([]db.SchemaInfo{}, nil)
				req := api.ListSchemaRequest{}
				req.Session = &api.Session{ID: "sessionid"}
				actualschemas, err := testGpssServer.ListSchema(context.Background(), &req)
				Expect(err).Should(BeNil())
				Expect(actualschemas.Schemas).Should(BeEmpty())
			})

			It("ListSchema succeed", func() {
				schemas := []db.SchemaInfo{
					{Name: "schema1", Owner: "owner1"},
					{Name: "schema2", Owner: "owner2"},
				}
				mockCheckRequestHelper.EXPECT().CheckListSchemaRequest(gomock.Any()).Return(nil)
				mockSessionManager.EXPECT().GetSession("sessionid").Return(&Session{conn: mockConn}, true)
				mockConn.EXPECT().ListSchema().Return(schemas, nil)
				req := api.ListSchemaRequest{}
				req.Session = &api.Session{ID: "sessionid"}
				actualschemas, err := testGpssServer.ListSchema(context.Background(), &req)
				Expect(err).Should(BeNil())
				Expect(actualschemas.Schemas[0].Name).Should(Equal("schema1"))
				Expect(actualschemas.Schemas[0].Owner).Should(Equal("owner1"))
				Expect(actualschemas.Schemas[1].Name).Should(Equal("schema2"))
				Expect(actualschemas.Schemas[1].Owner).Should(Equal("owner2"))
			})
		})
	})

	Describe("List table test suite", func() {
		Context("List table", func() {
			It("ListTable should fail if CheckListTableRequest failed", func() {
				mockCheckRequestHelper.EXPECT().CheckListTableRequest(gomock.Any()).Return(fmt.Errorf("failed"))
				req := api.ListTableRequest{}
				_, err := testGpssServer.ListTable(context.Background(), &req)
				Expect(err).Should(Equal(status.Error(codes.InvalidArgument, "failed")))
			})

			It("ListTable should fail if GetSession failed", func() {
				mockCheckRequestHelper.EXPECT().CheckListTableRequest(gomock.Any()).Return(nil)
				mockSessionManager.EXPECT().GetSession(gomock.Any()).Return(nil, false)
				req := api.ListTableRequest{}
				req.Session = &api.Session{ID: "sessionid"}
				_, err := testGpssServer.ListTable(context.Background(), &req)
				Expect(err).Should(Equal(status.Error(codes.Internal, "session not exists: sessionid")))
			})

			It("ListTable should fail if db ListTable failed", func() {
				mockCheckRequestHelper.EXPECT().CheckListTableRequest(gomock.Any()).Return(nil)
				mockSessionManager.EXPECT().GetSession("sessionid").Return(&Session{conn: mockConn}, true)
				req := api.ListTableRequest{}
				req.Schema = "public"
				req.Session = &api.Session{ID: "sessionid"}
				mockConn.EXPECT().ListTable("public").Return(nil, fmt.Errorf("failed"))
				_, err := testGpssServer.ListTable(context.Background(), &req)
				Expect(err).Should(Equal(status.Error(codes.Internal, "failed")))
			})

			It("ListTable should return empty result if the schema has no table", func() {
				mockCheckRequestHelper.EXPECT().CheckListTableRequest(gomock.Any()).Return(nil)
				mockSessionManager.EXPECT().GetSession("sessionid").Return(&Session{conn: mockConn}, true)
				mockConn.EXPECT().ListTable("").Return([]db.TableInfo{}, nil)
				req := api.ListTableRequest{}
				req.Session = &api.Session{ID: "sessionid"}
				actualtables, err := testGpssServer.ListTable(context.Background(), &req)
				Expect(err).Should(BeNil())
				Expect(actualtables.Tables).Should(BeEmpty())
			})

			It("ListTable succeed", func() {
				tableInfo := []db.TableInfo{
					{Name: "table1", Type: "table"},
					{Name: "table2", Type: "view"},
					{Name: "table3", Type: "index"},
					{Name: "table4", Type: "sequence"},
					{Name: "table5", Type: "special"},
					{Name: "table6", Type: "aaaaa"},
				}
				mockCheckRequestHelper.EXPECT().CheckListTableRequest(gomock.Any()).Return(nil)
				mockSessionManager.EXPECT().GetSession("sessionid").Return(&Session{conn: mockConn}, true)
				mockConn.EXPECT().ListTable("").Return(tableInfo, nil)

				req := api.ListTableRequest{}
				req.Session = &api.Session{ID: "sessionid"}

				actualtables, err := testGpssServer.ListTable(context.Background(), &req)
				Expect(err).Should(BeNil())
				Expect(actualtables.Tables[0].Name).Should(Equal("table1"))
				Expect(actualtables.Tables[1].Name).Should(Equal("table2"))
				Expect(actualtables.Tables[2].Name).Should(Equal("table3"))
				Expect(actualtables.Tables[3].Name).Should(Equal("table4"))
				Expect(actualtables.Tables[4].Name).Should(Equal("table5"))
				Expect(actualtables.Tables[5].Name).Should(Equal("table6"))
				Expect(actualtables.Tables[0].Type).Should(Equal(api.RelationType_Table))
				Expect(actualtables.Tables[1].Type).Should(Equal(api.RelationType_View))
				Expect(actualtables.Tables[2].Type).Should(Equal(api.RelationType_Index))
				Expect(actualtables.Tables[3].Type).Should(Equal(api.RelationType_Sequence))
				Expect(actualtables.Tables[4].Type).Should(Equal(api.RelationType_Special))
				Expect(actualtables.Tables[5].Type).Should(Equal(api.RelationType_Other))

				req.Schema = "test"
				mockCheckRequestHelper.EXPECT().CheckListTableRequest(gomock.Any()).Return(nil)
				mockSessionManager.EXPECT().GetSession("sessionid").Return(&Session{conn: mockConn}, true)
				mockConn.EXPECT().ListTable("test").Return(tableInfo, nil)
				actualtables, err = testGpssServer.ListTable(context.Background(), &req)
				Expect(err).Should(BeNil())
			})
		})
	})

	Describe("DescribeTable test suite", func() {
		It("DescribeTable should fail if CheckDescribeTableRequest failed", func() {
			mockCheckRequestHelper.EXPECT().CheckDescribeTableRequest(gomock.Any()).Return(fmt.Errorf("failed"))
			req := api.DescribeTableRequest{}
			_, err := testGpssServer.DescribeTable(context.Background(), &req)
			Expect(err).Should(Equal(status.Error(codes.InvalidArgument, "failed")))
		})

		It("DescribeTable should fail if CheckTableExist fail", func() {
			mockCheckRequestHelper.EXPECT().CheckDescribeTableRequest(gomock.Any()).Return(nil)
			mockSessionManager.EXPECT().GetSession("sessionid").Return(&Session{conn: mockConn}, true)

			req := api.DescribeTableRequest{}
			req.Session = &api.Session{ID: "sessionid"}
			req.SchemaName = "public"
			req.TableName = "test"
			mockConn.EXPECT().CheckTableExist("public", "test").Return(false, fmt.Errorf("failed"))

			_, err := testGpssServer.DescribeTable(context.Background(), &req)
			Expect(err).Should(Equal(status.Error(codes.Internal, "failed")))
		})

		It("DescribeTable should fail if the table doesn't exist", func() {
			mockCheckRequestHelper.EXPECT().CheckDescribeTableRequest(gomock.Any()).Return(nil)
			mockSessionManager.EXPECT().GetSession("sessionid").Return(&Session{conn: mockConn}, true)

			req := api.DescribeTableRequest{}
			req.Session = &api.Session{ID: "sessionid"}
			req.SchemaName = "public"
			req.TableName = "test"
			mockConn.EXPECT().CheckTableExist("public", "test").Return(false, nil)
			_, err := testGpssServer.DescribeTable(context.Background(), &req)
			Expect(err).Should(Equal(status.Error(codes.InvalidArgument, "Table not found: public.test")))
		})

		It("DescribeTable should fail if db DescribeTable fail", func() {
			mockCheckRequestHelper.EXPECT().CheckDescribeTableRequest(gomock.Any()).Return(nil)
			mockSessionManager.EXPECT().GetSession("sessionid").Return(&Session{conn: mockConn}, true)

			req := api.DescribeTableRequest{}
			req.Session = &api.Session{ID: "sessionid"}
			req.SchemaName = "public"
			req.TableName = "test"
			mockConn.EXPECT().CheckTableExist("public", "test").Return(true, nil)
			mockConn.EXPECT().DescribeTable("public", "test").Return(nil, fmt.Errorf("failed"))

			_, err := testGpssServer.DescribeTable(context.Background(), &req)
			Expect(err).Should(Equal(status.Error(codes.Internal, "failed")))
		})

		It("DescribeTable succeed", func() {
			mockCheckRequestHelper.EXPECT().CheckDescribeTableRequest(gomock.Any()).Return(nil)
			mockSessionManager.EXPECT().GetSession("sessionid").Return(&Session{conn: mockConn}, true)

			req := api.DescribeTableRequest{}
			req.Session = &api.Session{ID: "sessionid"}
			req.SchemaName = "public"
			req.TableName = "test"

			columns := []db.ColumnType{
				&db.ColumnAttribute{ColumnName: "c1", Type: "INT4"},
			}
			mockConn.EXPECT().CheckTableExist("public", "test").Return(true, nil)
			mockConn.EXPECT().DescribeTable("public", "test").Return(columns, nil)

			cols, err := testGpssServer.DescribeTable(context.Background(), &req)
			Expect(err).Should(BeNil())
			Expect(cols.Columns[0].Name).Should(Equal("c1"))
			Expect(cols.Columns[0].DatabaseType).Should(Equal("INT4"))
		})
	})

	Describe("getErrorLimit test suite", func() {
		It("Insert errorlimit", func() {
			request := &api.OpenRequest{
				Option: &api.OpenRequest_InsertOption{
					InsertOption: &api.InsertOption{
						ErrorLimitCount:      int64(1000),
						ErrorLimitPercentage: int32(30),
					},
				},
			}
			count, percent := getErrorLimit(request)
			Expect(count).Should(Equal(int64(1000)))
			Expect(percent).Should(Equal(int32(30)))
		})

		It("Update errorlimit", func() {
			request := &api.OpenRequest{
				Option: &api.OpenRequest_UpdateOption{
					UpdateOption: &api.UpdateOption{
						ErrorLimitCount:      int64(1000),
						ErrorLimitPercentage: int32(30),
					},
				},
			}
			count, percent := getErrorLimit(request)
			Expect(count).Should(Equal(int64(1000)))
			Expect(percent).Should(Equal(int32(30)))
		})

		It("Merge errorlimit", func() {
			request := &api.OpenRequest{
				Option: &api.OpenRequest_MergeOption{
					MergeOption: &api.MergeOption{
						ErrorLimitCount:      int64(1000),
						ErrorLimitPercentage: int32(30),
					},
				},
			}
			count, percent := getErrorLimit(request)
			Expect(count).Should(Equal(int64(1000)))
			Expect(percent).Should(Equal(int32(30)))
		})
	})

	Describe("tableContainsColumns test suite", func() {
		It("Get table columns fail", func() {
			mockConn.EXPECT().DescribeTable(gomock.Any(), gomock.Any()).Return(nil, fmt.Errorf("error"))
			request := &api.OpenRequest{
				TableName: "table",
			}
			err := tableContainsColumns(request.SchemaName, request.TableName, []string{}, mockConn)
			Expect(err).Should(Equal(fmt.Errorf("error")))
		})

		It("table contains all the testing columns", func() {
			col1 := db.ColumnAttribute{ColumnName: "col1"}
			col2 := db.ColumnAttribute{ColumnName: "col2"}
			col3 := db.ColumnAttribute{ColumnName: "col3"}
			cols := []db.ColumnType{&col1, &col2, &col3}

			mockConn.EXPECT().DescribeTable(gomock.Any(), gomock.Any()).Return(cols, nil)
			columns := []string{"col1", "col3", "col2", "col3", "col1"}
			err := tableContainsColumns("", "", columns, mockConn)
			Expect(err).To(BeNil())
		})

		It("table doesn't contain one of the testing columns", func() {
			col1 := db.ColumnAttribute{ColumnName: "col1"}
			cols := []db.ColumnType{&col1}

			mockConn.EXPECT().DescribeTable(gomock.Any(), gomock.Any()).Return(cols, nil)
			columns := []string{"col5", "col1"}
			err := tableContainsColumns("", "", columns, mockConn)
			Expect(err).Should(Equal(fmt.Errorf("Missing column col5")))
		})
	})

	Describe("getRefColumns test suite", func() {
		It("Insert", func() {
			request := &api.OpenRequest{
				TableName: "table",
				Option: &api.OpenRequest_InsertOption{
					InsertOption: &api.InsertOption{
						InsertColumns: []string{"col1", "col2"},
					},
				},
			}

			columns := getRefColumns(request)
			result := []string{"col1", "col2"}
			Expect(columns).To(Equal(result))
		})

		It("Update", func() {
			request := &api.OpenRequest{
				TableName: "table",
				Option: &api.OpenRequest_UpdateOption{
					UpdateOption: &api.UpdateOption{
						UpdateColumns: []string{"col1", "col2"},
						MatchColumns:  []string{"col2", "col3"},
					},
				},
			}
			columns := getRefColumns(request)
			result := []string{"col2", "col3", "col1", "col2"}
			Expect(columns).To(Equal(result))
		})

		It("Merge", func() {
			request := &api.OpenRequest{
				TableName: "table",
				Option: &api.OpenRequest_MergeOption{
					MergeOption: &api.MergeOption{
						InsertColumns: []string{"col1", "col2", "col3"},
						UpdateColumns: []string{"col1", "col2"},
						MatchColumns:  []string{"col2", "col3"},
					},
				},
			}
			columns := getRefColumns(request)
			result := []string{"col1", "col2", "col3", "col2", "col3", "col1", "col2"}
			Expect(columns).To(Equal(result))
		})
	})

	Describe("PrepareExtTable test suite", func() {
		It("returns error when failed to check source table exist", func() {
			errMsg := "failed to check table"
			mockConn.EXPECT().CheckTableExist(gomock.Any(), gomock.Any()).Return(false, fmt.Errorf(errMsg))

			request := &api.OpenRequest{
				Session:    &api.Session{ID: "sessionid"},
				SchemaName: "a",
				TableName:  "b",
				Option: &api.OpenRequest_InsertOption{
					InsertOption: &api.InsertOption{
						InsertColumns: []string{"a"},
					},
				},
			}
			_, err := testGpssServer.PrepareExtTable(request, mockConn)
			Expect(err.Error()).Should(Equal(errMsg))
		})

		It("returns error when the source table does not exist", func() {
			mockConn.EXPECT().CheckTableExist(gomock.Any(), gomock.Any()).Return(false, nil)

			errMsg := "Table not found"
			request := &api.OpenRequest{
				Session:    &api.Session{ID: "sessionid"},
				SchemaName: "a",
				TableName:  "b",
				Option: &api.OpenRequest_InsertOption{
					InsertOption: &api.InsertOption{
						InsertColumns: []string{"a"},
					},
				},
			}
			_, err := testGpssServer.PrepareExtTable(request, mockConn)
			Expect(strings.Contains(err.Error(), errMsg)).Should(BeTrue())
		})

		It("returns error when the source table dose not contain the specified columns", func() {
			mockConn.EXPECT().CheckTableExist(gomock.Any(), gomock.Any()).Return(true, nil)

			columnName := "col1"
			errMsg := "missing columns"
			monkey.Patch(tableContainsColumns, func(_ string, _ string, cols []string, _ db.GPDBConnection) error {
				Expect(cols[0]).Should(Equal(columnName))
				return fmt.Errorf(errMsg)
			})

			request := &api.OpenRequest{
				Session:    &api.Session{ID: "sessionid"},
				SchemaName: "a",
				TableName:  "b",
				Option: &api.OpenRequest_InsertOption{
					InsertOption: &api.InsertOption{
						InsertColumns: []string{columnName},
					},
				},
			}
			_, err := testGpssServer.PrepareExtTable(request, mockConn)
			Expect(strings.Contains(err.Error(), errMsg)).Should(BeTrue())
		})
	})

	Describe("Test Open func test suite", func() {
		It("Open should fail if CheckOpenRequest fail", func() {
			mockCheckRequestHelper.EXPECT().CheckOpenRequest(gomock.Any()).Return(fmt.Errorf("check fail"))
			empty, err := testGpssServer.Open(context.Background(), &api.OpenRequest{})
			Expect(empty).Should(BeNil())
			Expect(err).Should(Equal(status.Error(codes.InvalidArgument, "check fail")))
		})

		It("Open should fail if Session doesn't exist", func() {
			mockCheckRequestHelper.EXPECT().CheckOpenRequest(gomock.Any()).Return(nil)
			mockSessionManager.EXPECT().GetSession(gomock.Any()).Return(nil, false)
			request := &api.OpenRequest{
				Session: &api.Session{ID: "sessionid"},
			}
			_, err := testGpssServer.Open(context.Background(), request)
			Expect(err).Should(Equal(status.Error(codes.Internal, fmt.Sprintf("session not exists: sessionid"))))
		})

		It("Open should fail if task already exists", func() {
			mockCheckRequestHelper.EXPECT().CheckOpenRequest(gomock.Any()).Return(nil)
			s := &Session{
				conn: mockConn,
				task: NewTask(),
			}

			s.task.Open()

			mockSessionManager.EXPECT().GetSession(gomock.Any()).Return(s, true)
			request := &api.OpenRequest{
				Session:    &api.Session{ID: "sessionid"},
				SchemaName: "a",
				TableName:  "b",
				Option: &api.OpenRequest_InsertOption{
					InsertOption: &api.InsertOption{
						InsertColumns: []string{"a"},
					},
				},
			}

			empty, err := testGpssServer.Open(context.Background(), request)
			Expect(empty).Should(BeNil())
			Expect(err).Should(Equal(status.Error(codes.Internal, "Load task is already opened")))
		})

		It("Open create exttable fail", func() {
			mockCheckRequestHelper.EXPECT().CheckOpenRequest(gomock.Any()).Return(nil)
			mockSessionManager.EXPECT().GetSession(gomock.Any()).Return(&Session{conn: mockConn, task: NewTask()}, true)
			monkey.PatchInstanceMethod(reflect.TypeOf(&GpssServer{}), "PrepareExtTable", func(_ *GpssServer, _ *api.OpenRequest, _ db.GPDBConnection) (string, error) {
				return "", fmt.Errorf("Failed to create external table")
			})
			request := &api.OpenRequest{
				Session:    &api.Session{ID: "sessionid"},
				SchemaName: "a",
				TableName:  "b",
			}

			_, err := testGpssServer.Open(context.Background(), request)
			Expect(err).Should(Equal(status.Error(codes.Internal, "Failed to create external table")))
		})

		It("Open insert operation, truncate failed", func() {
			mockCheckRequestHelper.EXPECT().CheckOpenRequest(gomock.Any()).Return(nil)
			s := &Session{conn: mockConn, task: NewTask()}
			mockSessionManager.EXPECT().GetSession(gomock.Any()).Return(s, true)
			monkey.PatchInstanceMethod(reflect.TypeOf(&GpssServer{}), "PrepareExtTable", func(_ *GpssServer, _ *api.OpenRequest, _ db.GPDBConnection) (string, error) {
				return `"schema"."exttable"`, nil
			})

			errMsg := "truncate failed"
			mockConn.EXPECT().Exec(gomock.Any()).Return(nil, fmt.Errorf(errMsg))
			mockServer.EXPECT().AddFlow(testGpssServer.GpssPrefix, `"schema"."exttable"`, gomock.Any())

			request := &api.OpenRequest{
				Session:    &api.Session{ID: "sessionid"},
				SchemaName: "schema",
				TableName:  "exttable",
				Option: &api.OpenRequest_InsertOption{
					InsertOption: &api.InsertOption{
						TruncateTable: true,
					},
				},
			}
			_, err := testGpssServer.Open(context.Background(), request)
			Expect(strings.Contains(err.Error(), errMsg)).Should(BeTrue())
		})

		It("Open insert operation, with truncate option", func() {
			s := &Session{conn: mockConn, task: NewTask()}
			mockCheckRequestHelper.EXPECT().CheckOpenRequest(gomock.Any()).Return(nil)
			mockSessionManager.EXPECT().GetSession(gomock.Any()).Return(s, true)
			monkey.PatchInstanceMethod(reflect.TypeOf(&GpssServer{}), "PrepareExtTable", func(_ *GpssServer, _ *api.OpenRequest, _ db.GPDBConnection) (string, error) {
				return `"schema"."exttable"`, nil
			})
			monkey.Patch(asyncExecInsert, func(_, _ string, _ []string, _ string, t *LoadTask, _ db.GPDBConnection) {
				t.EndQuery(nil)
				return
			})
			monkey.Patch(execPrePostSQL, func(_ string, _ db.GPDBConnection) error {
				return nil
			})

			mockServer.EXPECT().AddFlow(testGpssServer.GpssPrefix, `"schema"."exttable"`, gomock.Any())

			mockConn.EXPECT().Exec("TRUNCATE "+`"schema"."exttable"`).Return(nil, nil)

			request := &api.OpenRequest{
				Session:    &api.Session{ID: "sessionid"},
				SchemaName: "schema",
				TableName:  "exttable",
				Option: &api.OpenRequest_InsertOption{
					InsertOption: &api.InsertOption{
						TruncateTable: true,
					},
				},
			}
			_, err := testGpssServer.Open(context.Background(), request)
			Expect(err).Should(BeNil())

		})

		It("Open update operation", func() {
			mockCheckRequestHelper.EXPECT().CheckOpenRequest(gomock.Any()).Return(nil)
			mockSessionManager.EXPECT().GetSession(gomock.Any()).Return(&Session{conn: mockConn, task: NewTask()}, true)
			monkey.PatchInstanceMethod(reflect.TypeOf(&GpssServer{}), "PrepareExtTable", func(_ *GpssServer, _ *api.OpenRequest, _ db.GPDBConnection) (string, error) {
				return `"schema"."exttable"`, nil
			})
			monkey.Patch(asyncExecUpdate, func(_, _ string, _ []string, _ []string, _ string, _ string, t *LoadTask, _ db.GPDBConnection) {
				t.EndQuery(nil)
				return
			})
			monkey.Patch(execPrePostSQL, func(_ string, _ db.GPDBConnection) error {
				return nil
			})

			mockServer.EXPECT().AddFlow(testGpssServer.GpssPrefix, `"schema"."exttable"`, gomock.Any())
			request := &api.OpenRequest{
				Session:    &api.Session{ID: "sessionid"},
				SchemaName: "schema",
				TableName:  "exttable",
				Option: &api.OpenRequest_UpdateOption{
					UpdateOption: &api.UpdateOption{},
				},
			}
			_, err := testGpssServer.Open(context.Background(), request)
			Expect(err).Should(BeNil())
		})
	})

	Describe("Close func test suite", func() {
		It("Close fail if get session fail", func() {
			mockCheckRequestHelper.EXPECT().CheckCloseRequest(gomock.Any()).Return(fmt.Errorf("failed"))
			ret, err := testGpssServer.Close(context.Background(), &api.CloseRequest{})
			Expect(ret).Should(BeNil())
			Expect(err).Should(Equal(status.Error(codes.InvalidArgument, "failed")))
		})

		It("Close fail if get session fail", func() {
			mockCheckRequestHelper.EXPECT().CheckCloseRequest(gomock.Any()).Return(nil)
			mockSessionManager.EXPECT().GetSession(gomock.Any()).Return(nil, false)
			ret, err := testGpssServer.Close(context.Background(), &api.CloseRequest{
				Session: &api.Session{ID: "sessionid"},
			})
			Expect(ret).Should(BeNil())
			Expect(err).Should(Equal(status.Error(codes.Internal, "session not exists: sessionid")))
		})

		It("Close failed if task close fail", func() {
			sess := &Session{conn: mockConn, task: NewTask(), dataFlow: flow.NewChannel(10 * time.Second)}
			mockCheckRequestHelper.EXPECT().CheckCloseRequest(gomock.Any()).Return(nil)
			mockSessionManager.EXPECT().GetSession(gomock.Any()).Return(sess, true)
			mockServer.EXPECT().DeleteFlow(testGpssServer.GpssPrefix, gomock.Any())
			monkey.PatchInstanceMethod(reflect.TypeOf(&LoadTask{}), "Close", func(_ *LoadTask) error {
				return fmt.Errorf("task failed")
			})

			ret, err := testGpssServer.Close(context.Background(), &api.CloseRequest{
				Session: &api.Session{ID: "sessionid"},
			})

			Expect(ret).Should(BeNil())
			Expect(err).Should(Equal(status.Error(codes.Internal, "task failed")))
		})

		It("Close succeed", func() {
			task := NewTask()
			task.affectedRows = 10
			task.dataCount = 100
			sess := &Session{task: task, dataFlow: flow.NewChannel(10 * time.Second)}
			mockCheckRequestHelper.EXPECT().CheckCloseRequest(gomock.Any()).Return(nil)
			mockSessionManager.EXPECT().GetSession(gomock.Any()).Return(sess, true)
			monkey.PatchInstanceMethod(reflect.TypeOf(&LoadTask{}), "Close", func(_ *LoadTask) error {
				return nil
			})
			mockServer.EXPECT().DeleteFlow(testGpssServer.GpssPrefix, gomock.Any())
			ret, err := testGpssServer.Close(context.Background(), &api.CloseRequest{
				Session: &api.Session{ID: "sessionid"},
			})

			Expect(err).Should(BeNil())
			Expect(ret).Should(Equal(&api.TransferStats{SuccessCount: 10, ErrorCount: 90}))
		})

		It("Close succeed with random ext table", func() {
			task := NewTask()
			task.affectedRows = 10
			task.dataCount = 100
			task.extTableName = `"schema"."exttable"`
			sess := &Session{conn: mockConn, task: task, dataFlow: flow.NewChannel(10 * time.Second)}
			mockCheckRequestHelper.EXPECT().CheckCloseRequest(gomock.Any()).Return(nil)
			mockSessionManager.EXPECT().GetSession(gomock.Any()).Return(sess, true)
			mockConn.EXPECT().Select(gomock.Any(), gomock.Any()).Do(func(s interface{}, sql string) {
				stats := s.(*[]ExtTableErrLog)
				*stats = append(*stats, ExtTableErrLog{"ts1", "errmsg1", "rawdata1"})
				*stats = append(*stats, ExtTableErrLog{"ts2", "errmsg2", "rawdata2"})
				fmt.Println(sql)
			})
			mockConn.EXPECT().Exec(`DROP EXTERNAL TABLE IF EXISTS "schema"."exttable"`).Return(nil, nil)
			monkey.PatchInstanceMethod(reflect.TypeOf(&LoadTask{}), "Close", func(_ *LoadTask) error {
				return nil
			})

			mockServer.EXPECT().DeleteFlow(testGpssServer.GpssPrefix, gomock.Any())
			testGpssServer.ReuseTables = false
			ret, err := testGpssServer.Close(context.Background(), &api.CloseRequest{
				Session:      &api.Session{ID: "sessionid"},
				MaxErrorRows: -1,
			})

			Expect(err).Should(BeNil())
			Expect(ret.SuccessCount).To(Equal(int64(10)))
			Expect(ret.ErrorCount).To(Equal(int64(90)))
			Expect(len(ret.ErrorRows)).To(Equal(2))
			Expect(ret.ErrorRows[0]).To(Equal("{ts1 errmsg1 rawdata1}"))
			Expect(ret.ErrorRows[1]).To(Equal("{ts2 errmsg2 rawdata2}"))
		})
	})

	Describe("Test Write func test suite", func() {
		It("Write faile due to CheckWriteRequest", func() {
			mockCheckRequestHelper.EXPECT().CheckWriteRequest(gomock.Any()).Return(fmt.Errorf("failed"))
			ret, err := testGpssServer.Write(context.Background(), &api.WriteRequest{})
			Expect(ret).Should(BeNil())
			Expect(err).Should(Equal(status.Error(codes.InvalidArgument, "failed")))
		})

		It("Write returns error when query failed", func() {
			row1 := &api.RowData{}
			row2 := &api.RowData{}
			task := NewTask()
			sess := &Session{conn: mockConn, task: task, dataFlow: flow.NewChannel(10 * time.Second)}
			errMsg := "query failed"

			mockCheckRequestHelper.EXPECT().CheckWriteRequest(gomock.Any()).Return(nil)
			mockSessionManager.EXPECT().GetSession(gomock.Any()).Return(sess, true)

			task.Open()
			go func() {
				sess.dataFlow.Get(context.Background())
			}()

			task.err = fmt.Errorf(errMsg)
			ret, err := testGpssServer.Write(context.Background(), &api.WriteRequest{
				Session: &api.Session{ID: "sessionid"},
				Rows:    []*api.RowData{row1, row2}})
			Expect(ret).Should(BeNil())
			Expect(err).Should(Equal(status.Error(codes.Internal, errMsg)))
		})

		It("Write succeed", func() {
			row1 := &api.RowData{Data: []byte{0x1, 0x2, 0x3}}
			task := NewTask()
			sess := &Session{conn: mockConn, task: task, dataFlow: flow.NewChannel(10 * time.Second)}
			var data [][]byte

			mockCheckRequestHelper.EXPECT().CheckWriteRequest(gomock.Any()).Return(nil)
			mockSessionManager.EXPECT().GetSession(gomock.Any()).Return(sess, true)
			mockConn.EXPECT().GetDBTime().Return("2019-08-30 09:36:27.042858+00", nil)

			task.conn = mockConn
			task.Open()
			task.StartQuery()
			go func() {
				mockConn.EXPECT().GetDBTime().Return("2019-08-30 10:36:27.042858+00", nil)
				data = sess.dataFlow.Get(context.Background()).GetData()
				task.EndQuery(nil)
			}()

			ret, err := testGpssServer.Write(context.Background(), &api.WriteRequest{
				Session: &api.Session{ID: "sessionid"},
				Rows:    []*api.RowData{row1}})
			Expect(err).Should(BeNil())
			Expect(ret).Should(Equal(&protobuf.Empty{}))

			//task.EndQuery(nil)
			err = task.Close()
			Expect(err).Should(BeNil())
			Expect(len(data)).Should(Equal(1))
			res := data[0]
			Expect(len(res)).Should(Equal(8 + len(row1.Data)))
			Expect(binary.LittleEndian.Uint32(res[0:4])).Should(Equal(uint32(0x12345678)))
			Expect(binary.LittleEndian.Uint32(res[4:8])).Should(Equal(uint32(len(row1.Data))))
			Expect(res[8:]).Should(Equal([]byte{0x1, 0x2, 0x3}))
		})
	})
})
