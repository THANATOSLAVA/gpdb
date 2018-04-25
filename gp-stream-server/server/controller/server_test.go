package controller

import (
	"fmt"
	"reflect"
	"sync"

	gomock "github.com/golang/mock/gomock"
	"github.com/golang/protobuf/proto"
	protobuf "github.com/golang/protobuf/ptypes/empty"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/bouk/monkey"

	api "github.com/greenplum-db/gpss/server/api/proto/go"
	"github.com/greenplum-db/gpss/utils/db"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"golang.org/x/net/context"
)

var _ = Describe("Server API test suite", func() {
	var (
		ctrl                   *gomock.Controller
		mockSessionManager     *MockSessionManager
		mockConn               *db.MockGPDBConnection
		mockCheckRequestHelper *MockCheckRequestHelper
	)
	BeforeEach(func() {
		ctrl = gomock.NewController(T)
		mockSessionManager = NewMockSessionManager(ctrl)
		mockConn = db.NewMockGPDBConnection(ctrl)
		mockCheckRequestHelper = NewMockCheckRequestHelper(ctrl)
		S.helper = mockCheckRequestHelper
		S.manager = mockSessionManager
	})

	AfterEach(func() {

		ctrl.Finish()
		overrideManager = nil
		monkey.UnpatchAll()

	})
	Describe("Connect test suite", func() {
		Context("Connect Succeed", func() {

			It("Should return an session object with positive id", func() {
				request := &api.ConnectRequest{
					Username: "user",
					Password: "pass",
					Host:     "host",
					Port:     5432,
				}
				mockSessionManager.EXPECT().NewSession("user", "pass", "host", 5432).Return("session1", nil)
				sess, err := S.Connect(context.Background(), request)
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
					Port:     5432,
				}

				mockSessionManager.EXPECT().NewSession("user", "pass", "host", 5432).Return("session1", nil)
				mockSessionManager.EXPECT().NewSession("user", "pass", "host", 5432).Return("session2", nil)
				sess, err := S.Connect(context.Background(), request)
				sess2, err2 := S.Connect(context.Background(), request)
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
				mockSessionManager.EXPECT().NewSession("", "", "", 0).Return("", fmt.Errorf("new session failed"))

				request := &api.ConnectRequest{}
				sess, err := S.Connect(context.Background(), request)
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
			empty, err := S.Disconnect(context.Background(), sess)
			Expect(empty).ShouldNot(BeNil())
			Expect(empty).Should(Equal(&protobuf.Empty{}))
			Expect(err).Should(BeNil())
		})

		It("failed invoke Disconnect function once due to no session exist", func() {
			mockSessionManager.EXPECT().DelSession("sessionid").Return(fmt.Errorf("del session failed"))
			sess := &api.Session{ID: "sessionid"}
			empty, err := S.Disconnect(context.Background(), sess)
			Expect(empty).ShouldNot(BeNil())
			Expect(empty).Should(Equal(&protobuf.Empty{}))
			Expect(err).Should(BeEquivalentTo(status.Error(codes.Internal, "del session failed")))
		})
	})

	Describe("buildConnString test suite", func() {
		BeforeEach(func() {
			monkey.UnpatchAll()
		})
		It("Full", func() {
			optstr := buildConnString(&api.ConnectRequest{Host: "host1", Port: 32, Username: "user1", Password: "p1", DB: "db1", UseSSL: true})
			Expect(optstr).Should(Equal("host=host1 port=32 user=user1 password=p1 dbname=db1 sslmode=verify-full"))
		})

		It("NoSSL", func() {
			optstr := buildConnString(&api.ConnectRequest{Host: "host1", Port: 32, Username: "user1", Password: "p1", DB: "db1", UseSSL: false})
			Expect(optstr).Should(Equal("host=host1 port=32 user=user1 password=p1 dbname=db1 sslmode=disable"))
		})

		It("NoHost", func() {
			optstr := buildConnString(&api.ConnectRequest{Host: "", Port: 32, Username: "user1", Password: "p1", DB: "db1", UseSSL: false})
			Expect(optstr).Should(Equal("port=32 user=user1 password=p1 dbname=db1 sslmode=disable"))
		})

		It("NoPort", func() {
			optstr := buildConnString(&api.ConnectRequest{Host: "host1", Port: 0, Username: "user1", Password: "p1", DB: "db1", UseSSL: false})
			Expect(optstr).Should(Equal("host=host1 user=user1 password=p1 dbname=db1 sslmode=disable"))
		})

		It("NoPassword", func() {
			optstr := buildConnString(&api.ConnectRequest{Host: "host1", Port: 32, Password: "p1", DB: "db1", UseSSL: false})
			Expect(optstr).Should(Equal("host=host1 port=32 password=p1 dbname=db1 sslmode=disable"))
		})

		It("NoUser", func() {
			optstr := buildConnString(&api.ConnectRequest{Host: "host1", Port: 32, Username: "user1", DB: "db1", UseSSL: false})
			Expect(optstr).Should(Equal("host=host1 port=32 user=user1 dbname=db1 sslmode=disable"))
		})

		It("NoDB", func() {
			optstr := buildConnString(&api.ConnectRequest{Host: "host1", Port: 32, Username: "user1", Password: "p1", UseSSL: false})
			Expect(optstr).Should(Equal("host=host1 port=32 user=user1 password=p1 sslmode=disable"))
		})

		It("Empty", func() {
			optstr := buildConnString(&api.ConnectRequest{UseSSL: false})
			Expect(optstr).Should(Equal("sslmode=disable"))
		})
	})

	Describe("List schema test suite", func() {
		Context("ListSchema", func() {
			It("ListSchema should fail if CheckListSchemaRequest failed", func() {
				mockCheckRequestHelper.EXPECT().CheckListSchemaRequest(gomock.Any()).Return(fmt.Errorf("failed"))
				req := api.ListSchemaRequest{}
				_, err := S.ListSchema(context.Background(), &req)
				Expect(err).Should(Equal(status.Error(codes.InvalidArgument, "failed")))
			})

			It("ListSchema should fail if GetSession failed", func() {
				mockCheckRequestHelper.EXPECT().CheckListSchemaRequest(gomock.Any()).Return(nil)
				mockSessionManager.EXPECT().GetSession("sessionid").Return(nil, false)
				req := api.ListSchemaRequest{}
				req.Session = &api.Session{ID: "sessionid"}
				_, err := S.ListSchema(context.Background(), &req)
				Expect(err).Should(Equal(status.Error(codes.Internal, "session not exists: sessionid")))
			})

			It("ListSchema should fail if db ListSchema failed", func() {
				mockCheckRequestHelper.EXPECT().CheckListSchemaRequest(gomock.Any()).Return(nil)
				mockSessionManager.EXPECT().GetSession("sessionid").Return(&Session{conn: mockConn}, true)
				req := api.ListSchemaRequest{}
				req.Session = &api.Session{ID: "sessionid"}
				mockConn.EXPECT().ListSchema().Return(nil, fmt.Errorf("failed"))
				_, err := S.ListSchema(context.Background(), &req)
				Expect(err).Should(Equal(status.Error(codes.Internal, "failed")))
			})

			It("ListSchema should return empty result if the database has no schema", func() {
				mockCheckRequestHelper.EXPECT().CheckListSchemaRequest(gomock.Any()).Return(nil)
				mockSessionManager.EXPECT().GetSession("sessionid").Return(&Session{conn: mockConn}, true)
				mockConn.EXPECT().ListSchema().Return([]db.SchemaInfo{}, nil)
				req := api.ListSchemaRequest{}
				req.Session = &api.Session{ID: "sessionid"}
				actualschemas, err := S.ListSchema(context.Background(), &req)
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
				actualschemas, err := S.ListSchema(context.Background(), &req)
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
				_, err := S.ListTable(context.Background(), &req)
				Expect(err).Should(Equal(status.Error(codes.InvalidArgument, "failed")))
			})

			It("ListTable should fail if GetSession failed", func() {
				mockCheckRequestHelper.EXPECT().CheckListTableRequest(gomock.Any()).Return(nil)
				mockSessionManager.EXPECT().GetSession(gomock.Any()).Return(nil, false)
				req := api.ListTableRequest{}
				req.Session = &api.Session{ID: "sessionid"}
				_, err := S.ListTable(context.Background(), &req)
				Expect(err).Should(Equal(status.Error(codes.Internal, "session not exists: sessionid")))
			})

			It("ListTable should fail if db ListTable failed", func() {
				mockCheckRequestHelper.EXPECT().CheckListTableRequest(gomock.Any()).Return(nil)
				mockSessionManager.EXPECT().GetSession("sessionid").Return(&Session{conn: mockConn}, true)
				req := api.ListTableRequest{}
				req.Schema = "public"
				req.Session = &api.Session{ID: "sessionid"}
				mockConn.EXPECT().ListTable("public").Return(nil, fmt.Errorf("failed"))
				_, err := S.ListTable(context.Background(), &req)
				Expect(err).Should(Equal(status.Error(codes.Internal, "failed")))
			})

			It("ListTable should return empty result if the schema has no table", func() {
				mockCheckRequestHelper.EXPECT().CheckListTableRequest(gomock.Any()).Return(nil)
				mockSessionManager.EXPECT().GetSession("sessionid").Return(&Session{conn: mockConn}, true)
				mockConn.EXPECT().ListTable("").Return([]db.TableInfo{}, nil)
				req := api.ListTableRequest{}
				req.Session = &api.Session{ID: "sessionid"}
				actualtables, err := S.ListTable(context.Background(), &req)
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

				actualtables, err := S.ListTable(context.Background(), &req)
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
				actualtables, err = S.ListTable(context.Background(), &req)
				Expect(err).Should(BeNil())
			})
		})
	})

	Describe("DescribeTable test suite", func() {
		It("DescribeTable should fail if CheckDescribeTableRequest failed", func() {
			mockCheckRequestHelper.EXPECT().CheckDescribeTableRequest(gomock.Any()).Return(fmt.Errorf("failed"))
			req := api.DescribeTableRequest{}
			_, err := S.DescribeTable(context.Background(), &req)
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

			_, err := S.DescribeTable(context.Background(), &req)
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
			_, err := S.DescribeTable(context.Background(), &req)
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

			_, err := S.DescribeTable(context.Background(), &req)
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

			cols, err := S.DescribeTable(context.Background(), &req)
			Expect(err).Should(BeNil())
			Expect(cols.Columns[0].Name).Should(Equal("c1"))
			Expect(cols.Columns[0].DatabaseType).Should(Equal("INT4"))
		})
	})

	Describe("getExtTableName test suite", func() {
		It("No errorlimit", func() {
			monkey.Patch(getErrorLimit, func(_ *api.OpenRequest) (int64, int32) {
				return int64(0), int32(0)
			})
			request := &api.OpenRequest{
				TableName: "table",
			}
			tableName := getExtTableName(request)
			Expect(tableName).Should(Equal("gpssext_aab9e1de16f38176f86d7a92ba337a8d"))
		})

		It("Error limit count", func() {
			monkey.Patch(getErrorLimit, func(_ *api.OpenRequest) (int64, int32) {
				return int64(1000), int32(0)
			})
			request := &api.OpenRequest{
				TableName: "table",
			}
			tableName := getExtTableName(request)
			Expect(tableName).Should(Equal("gpssext_ec70d53cc3be5afc02ee52b1d9337340"))
		})

		It("Error limit count", func() {
			monkey.Patch(getErrorLimit, func(_ *api.OpenRequest) (int64, int32) {
				return int64(0), int32(30)
			})
			request := &api.OpenRequest{
				TableName: "table",
			}
			tableName := getExtTableName(request)
			Expect(tableName).Should(Equal("gpssext_cb80fb8f1ba7e78090b7de53ed36788e"))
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
	Describe("checkExtTableColumns failed test suite", func() {
		It("Get table columns fail", func() {
			mockConn.EXPECT().DescribeTable(gomock.Any(), gomock.Any()).Return(nil, fmt.Errorf("error"))
			request := &api.OpenRequest{
				TableName: "table",
			}
			err := checkExtTableColumns(request, mockConn)
			Expect(err).Should(Equal(fmt.Errorf("error")))
		})
	})
	Describe("checkExtTableColumns test suite", func() {
		var (
			cols []db.ColumnType
		)

		BeforeEach(func() {
			col1 := db.ColumnAttribute{ColumnName: "col1"}
			col2 := db.ColumnAttribute{ColumnName: "col2"}
			col3 := db.ColumnAttribute{ColumnName: "col3"}

			cols = []db.ColumnType{&col1, &col2, &col3}

		})

		It("Insert success", func() {
			request := &api.OpenRequest{
				TableName: "table",
				Option: &api.OpenRequest_InsertOption{
					InsertOption: &api.InsertOption{
						InsertColumns: []string{"col1", "col2"},
					},
				},
			}
			mockConn.EXPECT().DescribeTable(gomock.Any(), gomock.Any()).Return(cols, nil)
			err := checkExtTableColumns(request, mockConn)
			Expect(err).Should(BeNil())
		})

		It("Insert fail", func() {
			request := &api.OpenRequest{
				TableName: "table",
				Option: &api.OpenRequest_InsertOption{
					InsertOption: &api.InsertOption{
						InsertColumns: []string{"col1", "col4"},
					},
				},
			}
			mockConn.EXPECT().DescribeTable(gomock.Any(), gomock.Any()).Return(cols, nil)
			err := checkExtTableColumns(request, mockConn)
			Expect(err).Should(Equal(fmt.Errorf("Missing column col4")))
		})

		It("Update success", func() {
			request := &api.OpenRequest{
				TableName: "table",
				Option: &api.OpenRequest_UpdateOption{
					UpdateOption: &api.UpdateOption{
						UpdateColumns: []string{"col1", "col2"},
						MatchColumns:  []string{"col2", "col3"},
					},
				},
			}
			mockConn.EXPECT().DescribeTable(gomock.Any(), gomock.Any()).Return(cols, nil)
			err := checkExtTableColumns(request, mockConn)
			Expect(err).Should(BeNil())
		})

		It("Update fail", func() {
			var request *api.OpenRequest
			var err error
			//update columns contain invalid column name
			request = &api.OpenRequest{
				TableName: "table",
				Option: &api.OpenRequest_UpdateOption{
					UpdateOption: &api.UpdateOption{
						UpdateColumns: []string{"col1", "col4"},
						MatchColumns:  []string{"col2", "col3"},
					},
				},
			}
			mockConn.EXPECT().DescribeTable(gomock.Any(), gomock.Any()).Return(cols, nil)
			err = checkExtTableColumns(request, mockConn)
			Expect(err).Should(Equal(fmt.Errorf("Missing column col4")))

			//match columns contain invalid column name
			request = &api.OpenRequest{
				TableName: "table",
				Option: &api.OpenRequest_UpdateOption{
					UpdateOption: &api.UpdateOption{
						UpdateColumns: []string{"col1", "col2"},
						MatchColumns:  []string{"col2", "col4"},
					},
				},
			}
			mockConn.EXPECT().DescribeTable(gomock.Any(), gomock.Any()).Return(cols, nil)
			err = checkExtTableColumns(request, mockConn)
			Expect(err).Should(Equal(fmt.Errorf("Missing column col4")))
		})

		It("Merge success", func() {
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
			mockConn.EXPECT().DescribeTable(gomock.Any(), gomock.Any()).Return(cols, nil)
			err := checkExtTableColumns(request, mockConn)
			Expect(err).Should(BeNil())
		})

		It("Merge fail", func() {
			var request *api.OpenRequest
			var err error
			//insert columns contain invalid column name
			request = &api.OpenRequest{
				TableName: "table",
				Option: &api.OpenRequest_MergeOption{
					MergeOption: &api.MergeOption{
						InsertColumns: []string{"col1", "col4"},
						UpdateColumns: []string{"col1", "col2"},
						MatchColumns:  []string{"col2", "col3"},
					},
				},
			}
			mockConn.EXPECT().DescribeTable(gomock.Any(), gomock.Any()).Return(cols, nil)
			err = checkExtTableColumns(request, mockConn)
			Expect(err).Should(Equal(fmt.Errorf("Missing column col4")))

			//update columns contain invalid column name
			request = &api.OpenRequest{
				TableName: "table",
				Option: &api.OpenRequest_MergeOption{
					MergeOption: &api.MergeOption{
						InsertColumns: []string{"col1", "col2"},
						UpdateColumns: []string{"col1", "col4"},
						MatchColumns:  []string{"col2", "col3"},
					},
				},
			}
			mockConn.EXPECT().DescribeTable(gomock.Any(), gomock.Any()).Return(cols, nil)
			err = checkExtTableColumns(request, mockConn)
			Expect(err).Should(Equal(fmt.Errorf("Missing column col4")))

			//match columns contain invalid column name
			request = &api.OpenRequest{
				TableName: "table",
				Option: &api.OpenRequest_MergeOption{
					MergeOption: &api.MergeOption{
						InsertColumns: []string{"col1", "col2"},
						UpdateColumns: []string{"col1", "col2"},
						MatchColumns:  []string{"col2", "col4"},
					},
				},
			}
			mockConn.EXPECT().DescribeTable(gomock.Any(), gomock.Any()).Return(cols, nil)
			err = checkExtTableColumns(request, mockConn)
			Expect(err).Should(Equal(fmt.Errorf("Missing column col4")))
		})
	})

	Describe("Test createExtTable suite", func() {
		BeforeEach(func() {
			monkey.Patch(getExtTableName, func(_ *api.OpenRequest) string {
				return "exttable"
			})
		})

		It("ext table exist", func() {
			var extSchemaTable string
			var err error
			//no staging schema
			request := &api.OpenRequest{
				SchemaName: "schema",
			}

			mockConn.EXPECT().CheckTableExist(gomock.Any(), gomock.Any()).Return(true, nil)
			m := ExtDescMatcher{Schema: "schema", Table: "exttable"}
			mockConn.EXPECT().CreateTable(&m).Return(`"schema"."exttable"`, nil)
			extSchemaTable, err = createExtTable(request, mockConn)
			Expect(err).Should(BeNil())
			Expect(extSchemaTable).Should(Equal(`"schema"."exttable"`))
			//staging schema
			request = &api.OpenRequest{
				SchemaName:    "schema",
				StagingSchema: "stagingschema",
			}

			mockConn.EXPECT().CheckTableExist(gomock.Any(), gomock.Any()).Return(true, nil)
			m.Schema = "stagingschema"
			mockConn.EXPECT().CreateTable(&m).Return(`"stagingschema"."exttable"`, nil)
			extSchemaTable, err = createExtTable(request, mockConn)
			Expect(err).Should(BeNil())
			Expect(extSchemaTable).Should(Equal(`"stagingschema"."exttable"`))
		})

		It("ext table not exist, error limit count", func() {

			request := &api.OpenRequest{
				SchemaName:    "schema",
				StagingSchema: "stagingschema",
				Option: &api.OpenRequest_InsertOption{
					InsertOption: &api.InsertOption{
						ErrorLimitCount: int64(1000),
					},
				},
			}
			m := ExtDescMatcher{Schema: "stagingschema", Table: "exttable", ErrorLimitCount: int64(1000)}
			mockConn.EXPECT().CheckTableExist(gomock.Any(), gomock.Any()).Return(false, nil)
			mockConn.EXPECT().CreateTable(&m).Return(`"stagingschema"."exttable"`, nil)
			extSchemaTable, err := createExtTable(request, mockConn)
			Expect(err).Should(BeNil())
			Expect(extSchemaTable).Should(Equal(`"stagingschema"."exttable"`))
		})

		It("ext table not exist, error limit percent", func() {

			request := &api.OpenRequest{
				SchemaName:    "schema",
				StagingSchema: "stagingschema",
				Option: &api.OpenRequest_InsertOption{
					InsertOption: &api.InsertOption{
						ErrorLimitPercentage: int32(30),
					},
				},
			}

			mockConn.EXPECT().CheckTableExist(gomock.Any(), gomock.Any()).Return(false, nil)
			m := ExtDescMatcher{Schema: "stagingschema", Table: "exttable", ErrorLimitPercentage: int32(30)}
			mockConn.EXPECT().CreateTable(&m).Return(`"stagingschema"."exttable"`, nil)
			extSchemaTable, err := createExtTable(request, mockConn)
			Expect(err).Should(BeNil())
			Expect(extSchemaTable).Should(Equal(`"stagingschema"."exttable"`))
		})

		It("check table exist fail", func() {
			request := &api.OpenRequest{
				SchemaName: "schema",
			}
			mockConn.EXPECT().CheckTableExist(gomock.Any(), gomock.Any()).Return(false, fmt.Errorf("check fail"))
			_, err := createExtTable(request, mockConn)
			Expect(err).Should(Equal(fmt.Errorf("check fail")))
		})

		It("create exttable fail", func() {
			mockConn.EXPECT().CheckTableExist(gomock.Any(), gomock.Any()).Return(false, nil)
			mockConn.EXPECT().CreateTable(gomock.Any()).Return("", fmt.Errorf("create table fail"))

			request := &api.OpenRequest{
				SchemaName:    "schema",
				StagingSchema: "stagingschema",
				TableName:     "tablename",
			}
			_, err := createExtTable(request, mockConn)
			Expect(err).Should(Equal(fmt.Errorf("create table fail")))
		})
	})

	Describe("Test Open func test suite", func() {
		It("Open should fail if CheckOpenRequest fail", func() {
			mockCheckRequestHelper.EXPECT().CheckOpenRequest(gomock.Any()).Return(fmt.Errorf("check fail"))
			empty, err := S.Open(context.Background(), &api.OpenRequest{})
			Expect(empty).Should(BeNil())
			Expect(err).Should(Equal(status.Error(codes.InvalidArgument, "check fail")))
		})

		It("Open should fail if Session doesn't exist", func() {
			mockCheckRequestHelper.EXPECT().CheckOpenRequest(gomock.Any()).Return(nil)
			mockSessionManager.EXPECT().GetSession(gomock.Any()).Return(nil, false)
			request := &api.OpenRequest{
				Session: &api.Session{ID: "sessionid"},
			}
			_, err := S.Open(context.Background(), request)
			Expect(err).Should(Equal(status.Error(codes.Internal, fmt.Sprintf("session not exists: sessionid"))))
		})
		It("Open should fail if session.Prepare fail", func() {
			mockCheckRequestHelper.EXPECT().CheckOpenRequest(gomock.Any()).Return(nil)
			s := &Session{
				conn: mockConn,
				busy: 1,
			}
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

			empty, err := S.Open(context.Background(), request)
			Expect(empty).Should(BeNil())
			Expect(err).Should(Equal(status.Error(codes.Internal, "Session is already opened")))
		})

		It("Open should fail if dst table check err", func() {
			mockCheckRequestHelper.EXPECT().CheckOpenRequest(gomock.Any()).Return(nil)
			mockSessionManager.EXPECT().GetSession(gomock.Any()).Return(&Session{conn: mockConn}, true)
			monkey.PatchInstanceMethod(reflect.TypeOf(&Session{}), "Prepare", func(_ *Session) bool { return true })
			mockConn.EXPECT().CheckTableExist(gomock.Any(), gomock.Any()).Return(false, fmt.Errorf("mock err"))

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
			_, err := S.Open(context.Background(), request)
			Expect(err).Should(Equal(status.Error(codes.Internal, "mock err")))
		})

		It("Open should fail if dst table not exists", func() {
			mockCheckRequestHelper.EXPECT().CheckOpenRequest(gomock.Any()).Return(nil)
			mockSessionManager.EXPECT().GetSession(gomock.Any()).Return(&Session{conn: mockConn}, true)
			monkey.PatchInstanceMethod(reflect.TypeOf(&Session{}), "Prepare", func(_ *Session) bool { return true })
			mockConn.EXPECT().CheckTableExist(gomock.Any(), gomock.Any()).Return(false, nil)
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
			_, err := S.Open(context.Background(), request)
			Expect(err).Should(Equal(status.Error(codes.InvalidArgument, `Table not found: "a"."b"`)))
		})

		It("Open should fail if some columns not exists in ext table", func() {
			mockCheckRequestHelper.EXPECT().CheckOpenRequest(gomock.Any()).Return(nil)
			mockSessionManager.EXPECT().GetSession(gomock.Any()).Return(&Session{conn: mockConn}, true)
			monkey.PatchInstanceMethod(reflect.TypeOf(&Session{}), "Prepare", func(_ *Session) bool { return true })
			mockConn.EXPECT().CheckTableExist(gomock.Any(), gomock.Any()).Return(true, nil)
			monkey.Patch(checkExtTableColumns, func(_ *api.OpenRequest, _ db.GPDBConnection) error {
				return fmt.Errorf("Some column not exists in dsttable")
			})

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
			_, err := S.Open(context.Background(), request)
			Expect(err).Should(Equal(status.Error(codes.InvalidArgument, "Some column not exists in dsttable")))
		})

		It("Open create exttable fail", func() {
			mockCheckRequestHelper.EXPECT().CheckOpenRequest(gomock.Any()).Return(nil)
			mockSessionManager.EXPECT().GetSession(gomock.Any()).Return(&Session{conn: mockConn}, true)
			monkey.PatchInstanceMethod(reflect.TypeOf(&Session{}), "Prepare", func(_ *Session) bool { return true })
			mockConn.EXPECT().CheckTableExist(gomock.Any(), gomock.Any()).Return(true, nil)
			monkey.Patch(checkExtTableColumns, func(_ *api.OpenRequest, _ db.GPDBConnection) error { return nil })
			monkey.Patch(createExtTable, func(_ *api.OpenRequest, _ db.GPDBConnection) (string, error) {
				return "", fmt.Errorf("create exttable fail")
			})
			request := &api.OpenRequest{
				Session:    &api.Session{ID: "sessionid"},
				SchemaName: "a",
				TableName:  "b",
			}
			_, err := S.Open(context.Background(), request)
			Expect(err).Should(Equal(status.Error(codes.Internal, "create exttable fail")))
		})

		It("Open insert operation", func() {
			mockCheckRequestHelper.EXPECT().CheckOpenRequest(gomock.Any()).Return(nil)
			s := &Session{conn: mockConn}
			mockSessionManager.EXPECT().GetSession(gomock.Any()).Return(s, true)
			//monkey.PatchInstanceMethod(reflect.TypeOf(&Session{}), "Prepare", func(_ *Session) bool { return true })
			mockConn.EXPECT().CheckTableExist(gomock.Any(), gomock.Any()).Return(true, nil)
			monkey.Patch(checkExtTableColumns, func(_ *api.OpenRequest, _ db.GPDBConnection) error { return nil })
			monkey.Patch(createExtTable, func(_ *api.OpenRequest, _ db.GPDBConnection) (string, error) { return `"schema"."exttable"`, nil })
			mockSessionManager.EXPECT().RegisterChannel(`"schema"."exttable"`, gomock.Any()).Return(nil)

			insertCalled := false
			monkey.Patch(asyncExecInsert, func(_, _ string, _ []string, _ *Session) { insertCalled = true })
			request := &api.OpenRequest{
				Session:    &api.Session{ID: "sessionid"},
				SchemaName: "schema",
				TableName:  "exttable",
				Option: &api.OpenRequest_InsertOption{
					InsertOption: &api.InsertOption{},
				},
			}
			_, err := S.Open(context.Background(), request)
			Expect(err).Should(BeNil())
			Expect(insertCalled).Should(BeTrue())
		})

		It("Open update operation", func() {
			mockCheckRequestHelper.EXPECT().CheckOpenRequest(gomock.Any()).Return(nil)
			mockSessionManager.EXPECT().GetSession(gomock.Any()).Return(&Session{conn: mockConn}, true)
			//monkey.PatchInstanceMethod(reflect.TypeOf(&Session{}), "Prepare", func(_ *Session) bool { return true })
			mockConn.EXPECT().CheckTableExist(gomock.Any(), gomock.Any()).Return(true, nil)
			monkey.Patch(checkExtTableColumns, func(_ *api.OpenRequest, _ db.GPDBConnection) error { return nil })
			updateCalled := false
			monkey.Patch(asyncExecUpdate, func(_, _ string, _, _ []string, _ string, _ *Session) { updateCalled = true })
			monkey.Patch(createExtTable, func(_ *api.OpenRequest, _ db.GPDBConnection) (string, error) { return `"schema"."exttable"`, nil })
			mockSessionManager.EXPECT().RegisterChannel(`"schema"."exttable"`, gomock.Any()).Return(nil)

			request := &api.OpenRequest{
				Session:    &api.Session{ID: "sessionid"},
				SchemaName: "schema",
				TableName:  "exttable",
				Option: &api.OpenRequest_UpdateOption{
					UpdateOption: &api.UpdateOption{},
				},
			}
			_, err := S.Open(context.Background(), request)
			Expect(err).Should(BeNil())
			Expect(updateCalled).Should(BeTrue())
		})
	})

	Describe("Close func test suite", func() {
		It("Close fail if get session fail", func() {
			mockCheckRequestHelper.EXPECT().CheckCloseRequest(gomock.Any()).Return(fmt.Errorf("failed"))
			ret, err := S.Close(context.Background(), &api.CloseRequest{})
			Expect(ret).Should(BeNil())
			Expect(err).Should(Equal(status.Error(codes.InvalidArgument, "failed")))
		})

		It("Close fail if get session fail", func() {
			mockCheckRequestHelper.EXPECT().CheckCloseRequest(gomock.Any()).Return(nil)
			mockSessionManager.EXPECT().GetSession(gomock.Any()).Return(nil, false)
			ret, err := S.Close(context.Background(), &api.CloseRequest{
				Session: &api.Session{ID: "sessionid"},
			})
			Expect(ret).Should(BeNil())
			Expect(err).Should(Equal(status.Error(codes.Internal, "session not exists: sessionid")))
		})

		It("Close failed if session finish fail", func() {
			sess := &Session{conn: mockConn}
			mockCheckRequestHelper.EXPECT().CheckCloseRequest(gomock.Any()).Return(nil)
			mockSessionManager.EXPECT().GetSession(gomock.Any()).Return(sess, true)
			monkey.PatchInstanceMethod(reflect.TypeOf(sess), "Finish", func(_ *Session) error {
				return fmt.Errorf("finish fail")
			})
			ret, err := S.Close(context.Background(), &api.CloseRequest{
				Session: &api.Session{ID: "sessionid"},
			})

			Expect(ret).Should(BeNil())
			Expect(err).Should(Equal(status.Error(codes.InvalidArgument, "finish fail")))
		})

		It("Close succeed", func() {
			sess := &Session{}
			sess.affectedRows = 10
			sess.dataCount = 100
			mockCheckRequestHelper.EXPECT().CheckCloseRequest(gomock.Any()).Return(nil)
			mockSessionManager.EXPECT().GetSession(gomock.Any()).Return(sess, true)
			monkey.PatchInstanceMethod(reflect.TypeOf(sess), "Finish", func(_ *Session) error {
				return nil
			})
			ret, err := S.Close(context.Background(), &api.CloseRequest{
				Session: &api.Session{ID: "sessionid"},
			})

			Expect(err).Should(BeNil())
			Expect(ret).Should(Equal(&api.TransferStats{SuccessCount: 10, ErrorCount: 90}))
		})
	})

	Describe("Test Write func test suite", func() {
		It("Write faile due to CheckWriteRequest", func() {
			mockCheckRequestHelper.EXPECT().CheckWriteRequest(gomock.Any()).Return(fmt.Errorf("failed"))
			ret, err := S.Write(context.Background(), &api.WriteRequest{})
			Expect(ret).Should(BeNil())
			Expect(err).Should(Equal(status.Error(codes.InvalidArgument, "failed")))

		})

		It("Write failed when err is received from StatusChannel", func() {
			row1 := &api.RowData{}
			row2 := &api.RowData{}
			sess := &Session{conn: mockConn}
			sess.Prepare()

			mockCheckRequestHelper.EXPECT().CheckWriteRequest(gomock.Any()).Return(nil)
			mockSessionManager.EXPECT().GetSession(gomock.Any()).Return(sess, true)

			monkey.Patch(proto.Marshal, func(_ proto.Message) ([]byte, error) {
				return []byte{0x1, 0x2}, nil
			})
			go func() {
				for _ = range sess.DataChannel {
				}
			}()
			sess.StatusChannel <- fmt.Errorf("channel err")
			ret, err := S.Write(context.Background(), &api.WriteRequest{
				Session: &api.Session{ID: "sessionid"},
				Rows:    []*api.RowData{row1, row2}})
			Expect(ret).Should(BeNil())
			Expect(err).Should(Equal(status.Error(codes.Internal, "channel err")))
			err = sess.Finish()
			Expect(err.Error()).Should(Equal("channel err"))
		})

		It("Write reject because INSERT query early finish", func() {
			row1 := &api.RowData{}
			row2 := &api.RowData{}
			sess := &Session{conn: mockConn}
			sess.Prepare()

			mockCheckRequestHelper.EXPECT().CheckWriteRequest(gomock.Any()).Return(nil)
			mockSessionManager.EXPECT().GetSession(gomock.Any()).Return(sess, true)
			monkey.Patch(proto.Marshal, func(_ proto.Message) ([]byte, error) {
				return nil, nil
			})
			go func() {
				for _ = range sess.DataChannel {
				}
			}()
			sess.StatusChannel <- nil
			ret, err := S.Write(context.Background(), &api.WriteRequest{
				Session: &api.Session{ID: "sessionid"},
				Rows:    []*api.RowData{row1, row2}})
			Expect(ret).Should(Equal(&protobuf.Empty{}))
			Expect(err).Should(BeNil())
			Expect(<-sess.StatusChannel).Should(BeNil())
			Expect(sess.Finish()).Should(BeNil())
		})

		It("Write succeed", func() {
			row1 := &api.RowData{Data: []byte{0x1, 0x2, 0x3}}
			sess := &Session{conn: mockConn}
			sess.Prepare()

			mockCheckRequestHelper.EXPECT().CheckWriteRequest(gomock.Any()).Return(nil)
			mockSessionManager.EXPECT().GetSession(gomock.Any()).Return(sess, true)
			var data [][]byte
			g := sync.WaitGroup{}
			g.Add(1)
			go func() {
				for data = range sess.DataChannel {
				}
				g.Done()
			}()
			//sess.StatusChannel <- nil
			ret, err := S.Write(context.Background(), &api.WriteRequest{
				Session: &api.Session{ID: "sessionid"},
				Rows:    []*api.RowData{row1}})
			Expect(sess.Finish()).Should(BeNil())
			Expect(ret).Should(Equal(&protobuf.Empty{}))
			Expect(err).Should(BeNil())
			g.Wait()
			Expect(data[0]).Should(Equal([]byte{0x1, 0x2, 0x3}))
			//Expect(<-sess.StatusChannel).Should(BeNil())

		})

		It("Write reject", func() {
			row1 := &api.RowData{Data: []byte{0x1, 0x2, 0x3}}
			sess := &Session{conn: mockConn}
			sess.Prepare()

			mockCheckRequestHelper.EXPECT().CheckWriteRequest(gomock.Any()).Return(nil)
			mockSessionManager.EXPECT().GetSession(gomock.Any()).Return(sess, true)
			sess.StatusChannel <- nil
			ret, err := S.Write(context.Background(), &api.WriteRequest{
				Session: &api.Session{ID: "sessionid"},
				Rows:    []*api.RowData{row1}})
			Expect(ret).Should(Equal(&protobuf.Empty{}))
			Expect(err).Should(BeNil())
			Expect((<-sess.DataChannel)[0]).Should(Equal([]byte{0x1, 0x2, 0x3}))
			//Expect(<-sess.StatusChannel).Should(BeNil())
			Expect(sess.Finish()).Should(BeNil())

		})
	})
})

type ExtDescMatcher struct {
	Schema               string
	Table                string
	ErrorLimitCount      int64
	ErrorLimitPercentage int32
}

func (m *ExtDescMatcher) Matches(x interface{}) bool {
	ext := x.(*db.CreateTableDesc)

	schematable := ext.SchemaName == m.Schema && ext.TableName == m.Table
	if ext.ExtDesc == nil {
		return schematable
	}

	return schematable &&
		ext.ExtDesc.ErrorLimitCount == m.ErrorLimitCount &&
		ext.ExtDesc.ErrorLimitPercentage == m.ErrorLimitPercentage
}

func (m *ExtDescMatcher) String() string {
	return "ExtDescMatcher"
}
