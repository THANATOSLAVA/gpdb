package controller

import (
	"fmt"
	"strings"

	"github.com/pivotal/gp-stream-server/common"
	mock "github.com/pivotal/gp-stream-server/mocks"

	gomock "github.com/golang/mock/gomock"

	protobuf "github.com/golang/protobuf/ptypes/empty"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
	"github.com/pivotal/gp-stream-server/utils/db"

	"context"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	. "github.com/pivotal/gp-stream-server/utils/exttable"
)

var _ = Describe("Server API test suite", func() {
	var (
		ctrl                   *gomock.Controller
		mockSessionManager     *MockSessionManager
		mockConn               *mock.MockGPDBConnection
		mockCheckRequestHelper *MockCheckRequestHelper
		mockServerHelper       *MockServerHelper
		mockFlowManger         *mock.MockFlowManager
		mockEngine             *mock.MockLoadEngine
		testGpssServer         *GpssServer
	)

	BeforeEach(func() {
		ctrl = gomock.NewController(T)
		mockSessionManager = NewMockSessionManager(ctrl)
		mockConn = mock.NewMockGPDBConnection(ctrl)
		mockCheckRequestHelper = NewMockCheckRequestHelper(ctrl)
		mockServerHelper = NewMockServerHelper(ctrl)
		mockFlowManger = mock.NewMockFlowManager(ctrl)
		mockEngine = mock.NewMockLoadEngine(ctrl)

		testGpssServer = NewGpssServer(mockFlowManger, &common.Config{})
		testGpssServer.helper = mockCheckRequestHelper
		testGpssServer.serverHelper = mockServerHelper
		testGpssServer.manager = mockSessionManager
		testGpssServer.config.Gpfdist.ReuseTables = true
		testGpssServer.config.Auth = nil
	})

	AfterEach(func() {
		ctrl.Finish()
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
				session := &Session{ID: "session1", task: NewTask()}
				mockSessionManager.EXPECT().NewSession("db", "user", "pass", "host", 5432, gomock.Any()).Return(session, nil)
				sess, err := testGpssServer.Connect(context.Background(), request)
				Expect(err).Should(BeNil())
				Expect(sess).ShouldNot(BeNil())
				Expect(sess.GetID()).ShouldNot(BeEmpty())
				Expect(sess.GetID()).Should(BeEquivalentTo(session.ID))
			})
			It("Different request should return different session id", func() {
				request := &api.ConnectRequest{
					Username: "user",
					Password: "pass",
					Host:     "host",
					DB:       "db",
					Port:     5432,
				}

				session := &Session{ID: "session1", task: NewTask()}
				session2 := &Session{ID: "session2", task: NewTask()}
				mockSessionManager.EXPECT().NewSession("db", "user", "pass", "host", 5432, gomock.Any()).Return(session, nil)
				mockSessionManager.EXPECT().NewSession("db", "user", "pass", "host", 5432, gomock.Any()).Return(session2, nil)
				sess, err := testGpssServer.Connect(context.Background(), request)
				sess2, err2 := testGpssServer.Connect(context.Background(), request)
				Expect(err).Should(BeNil())
				Expect(sess.GetID()).ShouldNot(BeEmpty())
				Expect(sess.GetID()).Should(BeEquivalentTo(session.ID))
				Expect(err2).Should(BeNil())
				Expect(sess2.GetID()).ShouldNot(BeEmpty())
				Expect(sess2.GetID()).Should(BeEquivalentTo(session2.ID))
			})
		})

		Context("Connect Failed", func() {
			It("NewSession Failed", func() {
				mockSessionManager.EXPECT().NewSession("", "", "", "", 0, gomock.Any()).Return(nil, fmt.Errorf("new session failed"))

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
				_, err = testGpssServer.ListTable(context.Background(), &req)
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
			Expect(err).Should(Equal(status.Error(codes.Internal, "session not exists: sessionid")))
		})

		It("Open should fail if task already exists", func() {
			mockCheckRequestHelper.EXPECT().CheckOpenRequest(gomock.Any()).Return(nil)
			s := &Session{
				conn: mockConn,
				task: NewTask(),
			}

			err := s.task.Open()
			Expect(err).Should(BeNil())
			s.task.loadEngine = mockEngine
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
				Format: &api.OpenRequest_Proto{
					Proto: "PROTOBUF",
				},
			}
			mockEngine.EXPECT().InitEngineExecutor(gomock.Any(), gomock.Any()).Return(nil)
			mockEngine.EXPECT().Check().Return(nil)
			empty, err := testGpssServer.Open(context.Background(), request)
			Expect(empty).Should(BeNil())
			Expect(err).Should(Equal(status.Error(codes.Internal, "Load task is already opened")))
		})
		It("Open create exttable fail", func() {
			mockCheckRequestHelper.EXPECT().CheckOpenRequest(gomock.Any()).Return(nil)
			task := NewTask()
			task.loadEngine = mockEngine
			mockSessionManager.EXPECT().GetSession(gomock.Any()).Return(&Session{conn: mockConn, task: task}, true)

			request := &api.OpenRequest{
				Session:    &api.Session{ID: "sessionid"},
				SchemaName: "a",
				TableName:  "b",
				Option: &api.OpenRequest_InsertOption{
					InsertOption: &api.InsertOption{},
				},
				Format: &api.OpenRequest_Proto{
					Proto: "PROTOBUF",
				},
			}
			errMsg := "failed to create external table"
			mockEngine.EXPECT().InitEngineExecutor(gomock.Any(), gomock.Any()).Return(fmt.Errorf(errMsg))
			_, err := testGpssServer.Open(context.Background(), request)
			Expect(strings.Contains(err.Error(), errMsg)).Should(BeTrue())
		})

		It("Open insert operation, truncate failed", func() {
			mockCheckRequestHelper.EXPECT().CheckOpenRequest(gomock.Any()).Return(nil)
			task := NewTask()
			task.loadEngine = mockEngine
			s := &Session{conn: mockConn, task: task}
			mockSessionManager.EXPECT().GetSession(gomock.Any()).Return(s, true)
			errMsg := "truncate failed"
			mockFlowManger.EXPECT().Add(testGpssServer.GpssPrefix, gomock.Any(), gomock.Any())

			request := &api.OpenRequest{
				Session:    &api.Session{ID: "sessionid"},
				SchemaName: "schema",
				TableName:  "exttable",
				Option: &api.OpenRequest_InsertOption{
					InsertOption: &api.InsertOption{
						TruncateTable: true,
					},
				},
				Format: &api.OpenRequest_Proto{
					Proto: "PROTOBUF",
				},
			}
			mockEngine.EXPECT().InitEngineExecutor(gomock.Any(), gomock.Any()).Return(nil)
			mockEngine.EXPECT().Check().Return(nil)
			mockEngine.EXPECT().GetEngineUniqueID().Return("test_ext", nil)
			mockConn.EXPECT().Exec(gomock.Any()).Return(nil, fmt.Errorf(errMsg))
			_, err := testGpssServer.Open(context.Background(), request)
			Expect(strings.Contains(err.Error(), errMsg)).Should(BeTrue())
		})

		It("Open insert operation, with truncate option", func() {
			s := &Session{conn: mockConn, task: NewTask()}
			s.task.loadEngine = mockEngine
			mockCheckRequestHelper.EXPECT().CheckOpenRequest(gomock.Any()).Return(nil)
			mockSessionManager.EXPECT().GetSession(gomock.Any()).Return(s, true)
			mockServerHelper.EXPECT().AsyncExec(gomock.Any()).Do(func(t *LoadTask) {
				t.EndQuery(nil)
			})

			mockFlowManger.EXPECT().Add(testGpssServer.GpssPrefix, gomock.Any(), gomock.Any())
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
				Format: &api.OpenRequest_Proto{
					Proto: "PROTOBUF",
				},
			}
			mockEngine.EXPECT().InitEngineExecutor(gomock.Any(), gomock.Any()).Return(nil)
			mockEngine.EXPECT().Check().Return(nil)
			mockEngine.EXPECT().GetEngineUniqueID().Return(`"schema"."exttable"`, nil)
			_, err := testGpssServer.Open(context.Background(), request)
			Expect(err).Should(BeNil())

		})

		It("Open update operation", func() {
			mockCheckRequestHelper.EXPECT().CheckOpenRequest(gomock.Any()).Return(nil)
			task := NewTask()
			task.loadEngine = mockEngine
			mockSessionManager.EXPECT().GetSession(gomock.Any()).Return(&Session{conn: mockConn, task: task}, true)
			mockServerHelper.EXPECT().AsyncExec(gomock.Any()).Do(func(t *LoadTask) {
				t.EndQuery(nil)
			})

			mockFlowManger.EXPECT().Add(testGpssServer.GpssPrefix, gomock.Any(), gomock.Any())
			request := &api.OpenRequest{
				Session:    &api.Session{ID: "sessionid"},
				SchemaName: "schema",
				TableName:  "exttable",
				Option: &api.OpenRequest_UpdateOption{
					UpdateOption: &api.UpdateOption{},
				},
				Format: &api.OpenRequest_Proto{
					Proto: "PROTOBUF",
				},
			}
			mockEngine.EXPECT().InitEngineExecutor(gomock.Any(), gomock.Any()).Return(nil)
			mockEngine.EXPECT().Check().Return(nil)
			mockEngine.EXPECT().GetEngineUniqueID().Return("test_ext", nil)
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
			task := NewTask()
			err := task.Open()
			Expect(err).Should(BeNil())
			task.err = fmt.Errorf("task failed")
			task.loadEngine = mockEngine
			sess := &Session{conn: mockConn, task: task}
			mockCheckRequestHelper.EXPECT().CheckCloseRequest(gomock.Any()).Return(nil)
			mockSessionManager.EXPECT().GetSession(gomock.Any()).Return(sess, true)
			mockEngine.EXPECT().GetEngineUniqueID().Return("test_ext", nil)
			mockEngine.EXPECT().GetRejected(gomock.Any(), gomock.Any()).Return(int64(90), nil)
			mockFlowManger.EXPECT().Delete(testGpssServer.GpssPrefix, gomock.Any())

			ret, err := testGpssServer.Close(context.Background(), &api.CloseRequest{
				Session: &api.Session{ID: "sessionid"},
			})

			Expect(ret).Should(BeNil())
			Expect(err).Should(Equal(status.Error(codes.Internal, "task failed")))
		})

		It("Close succeed", func() {
			task := NewTask()
			err := task.Open()
			Expect(err).Should(BeNil())
			task.affectedRows = 10
			task.dataCount = 100
			task.loadEngine = mockEngine
			sess := &Session{conn: mockConn, task: task}
			mockCheckRequestHelper.EXPECT().CheckCloseRequest(gomock.Any()).Return(nil)
			mockSessionManager.EXPECT().GetSession(gomock.Any()).Return(sess, true)
			mockEngine.EXPECT().GetEngineUniqueID().Return("test_ext", nil)
			mockEngine.EXPECT().GetRejected(gomock.Any(), gomock.Any()).Return(int64(90), nil)
			mockFlowManger.EXPECT().Delete(testGpssServer.GpssPrefix, gomock.Any())
			mockEngine.EXPECT().GetErrorLogSQL(gomock.Any(), gomock.Any()).Return("")
			ret, err := testGpssServer.Close(context.Background(), &api.CloseRequest{
				Session: &api.Session{ID: "sessionid"},
			})

			Expect(err).Should(BeNil())
			Expect(ret).Should(Equal(&api.TransferStats{SuccessCount: 10, ErrorCount: 90}))
		})

		It("Close with abort flag", func() {
			task := NewTask()
			_ = task.Open()
			task.affectedRows = 10
			task.dataCount = 100
			task.loadEngine = mockEngine
			sess := &Session{conn: mockConn, task: task}
			mockCheckRequestHelper.EXPECT().CheckCloseRequest(gomock.Any()).Return(nil)
			mockSessionManager.EXPECT().GetSession(gomock.Any()).Return(sess, true)
			mockEngine.EXPECT().GetEngineUniqueID().Return("test_ext", nil)
			mockFlowManger.EXPECT().Delete(testGpssServer.GpssPrefix, gomock.Any())
			mockEngine.EXPECT().GetRejected(gomock.Any(), gomock.Any()).Return(int64(0), nil)
			ret, err := testGpssServer.Close(context.Background(), &api.CloseRequest{
				Session: &api.Session{ID: "sessionid"},
				Abort:   true,
			})

			Expect(err).Should(BeNil())
			Expect(task.dataCount).Should(Equal(int64(0)))
			Expect(ret).Should(Equal(&api.TransferStats{SuccessCount: 0, ErrorCount: 0}))
		})

		It("Close succeed with random ext table", func() {
			task := NewTask()
			err := task.Open()
			Expect(err).Should(BeNil())
			task.affectedRows = 10
			task.dataCount = 100
			task.loadEngine = mockEngine
			sess := &Session{conn: mockConn, task: task}
			mockCheckRequestHelper.EXPECT().CheckCloseRequest(gomock.Any()).Return(nil)
			mockSessionManager.EXPECT().GetSession(gomock.Any()).Return(sess, true)
			mockEngine.EXPECT().GetErrorLogSQL(gomock.Any(), gomock.Any()).Return("mocked_sql")
			mockConn.EXPECT().Select(gomock.Any(), "mocked_sql").Do(func(s interface{}, sql string) {
				stats := s.(*[]ExtTableErrLog)
				*stats = append(*stats, ExtTableErrLog{TimeStamp: "ts1", ErrMsg: "errmsg1", RawData: "rawdata1"})
				*stats = append(*stats, ExtTableErrLog{TimeStamp: "ts2", ErrMsg: "errmsg2", RawData: "rawdata2"})
				fmt.Println(sql)
			})
			mockConn.EXPECT().Exec(`DROP EXTERNAL TABLE IF EXISTS "schema"."exttable"`).Return(nil, nil)
			mockEngine.EXPECT().GetRejected(gomock.Any(), gomock.Any()).Return(int64(90), nil)

			mockEngine.EXPECT().GetEngineUniqueID().Return(`"schema"."exttable"`, nil)
			mockFlowManger.EXPECT().Delete(testGpssServer.GpssPrefix, gomock.Any())
			testGpssServer.config.Gpfdist.ReuseTables = false
			ret, err := testGpssServer.Close(context.Background(), &api.CloseRequest{
				Session:      &api.Session{ID: "sessionid"},
				MaxErrorRows: -1,
			})

			Expect(err).Should(BeNil())
			Expect(ret.SuccessCount).To(Equal(int64(10)))
			Expect(ret.ErrorCount).To(Equal(int64(90)))
			Expect(len(ret.ErrorRows)).To(Equal(2))
			Expect(ret.ErrorRows[0]).To(Equal("{ts1 rawdata1 errmsg1}"))
			Expect(ret.ErrorRows[1]).To(Equal("{ts2 rawdata2 errmsg2}"))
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
			sess := &Session{conn: mockConn, task: task}
			errMsg := "query failed"

			mockCheckRequestHelper.EXPECT().CheckWriteRequest(gomock.Any()).Return(nil)
			mockSessionManager.EXPECT().GetSession(gomock.Any()).Return(sess, true)

			_ = task.Open()
			go func() {
				task.dataFlow.Get(context.Background())
			}()

			task.err = fmt.Errorf(errMsg)
			ret, err := testGpssServer.Write(context.Background(), &api.WriteRequest{
				Session: &api.Session{ID: "sessionid"},
				Rows:    []*api.RowData{row1, row2}})
			Expect(ret).Should(BeNil())
			Expect(err).Should(Equal(status.Error(codes.Internal, errMsg)))
		})
	})
})
