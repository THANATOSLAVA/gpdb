package controller

import (
	"database/sql"
	"fmt"
	"reflect"

	gomock "github.com/golang/mock/gomock"
	google_protobuf2 "github.com/golang/protobuf/ptypes/empty"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/bouk/monkey"

	"github.com/greenplum-db/gpss/api"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"golang.org/x/net/context"
)

var _ = Describe("Server API test suite", func() {
	var (
		ctrl               *gomock.Controller
		mockSessionManager *MockSessionManager
	)
	BeforeSuite(func() {
		ctrl = gomock.NewController(T)
		mockSessionManager = NewMockSessionManager(ctrl)
	})
	AfterSuite(func() {
		ctrl.Finish()
	})
	BeforeEach(func() {
		monkey.Patch(buildConnString, func(*api.ConnectRequest) string {
			return "opt"
		})
		monkey.Patch(GetSessionManager, func() SessionManager {
			return mockSessionManager
		})
	})

	AfterEach(func() {
		monkey.UnpatchAll()
	})
	Describe("Connect test suite", func() {
		Context("Connect Succeed", func() {

			It("Should return an session object with positive id", func() {
				request := &api.ConnectRequest{}
				mockSessionManager.EXPECT().NewSession("opt").Return("session1", nil)
				sess, err := S.Connect(context.Background(), request)
				Expect(err).Should(BeNil())
				Expect(sess).ShouldNot(BeNil())
				Expect(sess.GetID()).ShouldNot(BeEmpty())
				Expect(sess.GetID()).Should(BeEquivalentTo("session1"))
			})
			It("Different request should return different session id", func() {
				request := &api.ConnectRequest{}
				mockSessionManager.EXPECT().NewSession("opt").Return("session1", nil)
				mockSessionManager.EXPECT().NewSession("opt").Return("session2", nil)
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
				mockSessionManager.EXPECT().NewSession("opt").Return("", fmt.Errorf("new session failed"))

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
			Expect(empty).Should(Equal(&google_protobuf2.Empty{}))
			Expect(err).Should(BeNil())
		})

		It("failed invoke Disconnect function once due to no session exist", func() {
			mockSessionManager.EXPECT().DelSession("sessionid").Return(fmt.Errorf("del session failed"))
			sess := &api.Session{ID: "sessionid"}
			empty, err := S.Disconnect(context.Background(), sess)
			Expect(empty).ShouldNot(BeNil())
			Expect(empty).Should(Equal(&google_protobuf2.Empty{}))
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
			It("ListSchema should fail if session is empty", func() {
				req := api.ListSchemaRequest{}
				_, err := S.ListSchema(context.Background(), &req)
				Expect(err).Should(Equal(status.Error(codes.InvalidArgument, "Empty session")))
			})

			It("ListSchema should fail if sessioin id is empty", func() {
				mockSessionManager.EXPECT().GetSession("").Return(nil, false)
				req := api.ListSchemaRequest{}
				req.Session = &api.Session{ID: ""}
				_, err := S.ListSchema(context.Background(), &req)
				Expect(err).Should(Equal(status.Error(codes.Internal, fmt.Sprintf("session not exists,sessionID:%s", req.Session.ID))))
			})

			It("ListSchema should fail if GetSession failed", func() {
				mockSessionManager.EXPECT().GetSession("sessionid").Return(nil, false)
				req := api.ListSchemaRequest{}
				req.Session = &api.Session{ID: "sessionid"}
				_, err := S.ListSchema(context.Background(), &req)
				Expect(err).Should(Equal(status.Error(codes.Internal, fmt.Sprintf("session not exists,sessionID:%s", req.Session.ID))))
			})

			It("ListSchema should fail if DB.Query failed", func() {
				mockSessionManager.EXPECT().GetSession("sessionid").Return(&Session{}, true)
				monkey.PatchInstanceMethod(reflect.TypeOf(&sql.DB{}), "Query", func(_ *sql.DB, _ string, _ ...interface{}) (*sql.Rows, error) {
					return nil, fmt.Errorf("query fail")
				})
				req := api.ListSchemaRequest{}
				req.Session = &api.Session{ID: "sessionid"}
				_, err := S.ListSchema(context.Background(), &req)
				Expect(err).Should(Equal(status.Error(codes.Internal, "query fail")))
			})

			It("ListSchema should fail if Rows.Scan failed", func() {
				mockSessionManager.EXPECT().GetSession("sessionid").Return(&Session{}, true)
				monkey.PatchInstanceMethod(reflect.TypeOf(&sql.DB{}), "Query", func(_ *sql.DB, _ string, _ ...interface{}) (*sql.Rows, error) {
					return &sql.Rows{}, nil
				})
				monkey.PatchInstanceMethod(reflect.TypeOf(&sql.Rows{}), "Scan", func(_ *sql.Rows, _ ...interface{}) error {
					return fmt.Errorf("scan fail")
				})
				monkey.PatchInstanceMethod(reflect.TypeOf(&sql.Rows{}), "Next", func(_ *sql.Rows) bool {
					return true
				})
				monkey.PatchInstanceMethod(reflect.TypeOf(&sql.Rows{}), "Close", func(_ *sql.Rows) error {
					return nil
				})
				req := api.ListSchemaRequest{}
				req.Session = &api.Session{ID: "sessionid"}
				_, err := S.ListSchema(context.Background(), &req)
				Expect(err).Should(Equal(status.Error(codes.Internal, "scan fail")))
			})

			It("ListSchema should fail if Rows.Err failed", func() {
				mockSessionManager.EXPECT().GetSession("sessionid").Return(&Session{}, true)
				monkey.PatchInstanceMethod(reflect.TypeOf(&sql.DB{}), "Query", func(_ *sql.DB, _ string, _ ...interface{}) (*sql.Rows, error) {
					return &sql.Rows{}, nil
				})
				monkey.PatchInstanceMethod(reflect.TypeOf(&sql.Rows{}), "Next", func(_ *sql.Rows) bool {
					return false
				})
				monkey.PatchInstanceMethod(reflect.TypeOf(&sql.Rows{}), "Close", func(_ *sql.Rows) error {
					return nil
				})
				monkey.PatchInstanceMethod(reflect.TypeOf(&sql.Rows{}), "Err", func(_ *sql.Rows) error {
					return fmt.Errorf("Rows.Err fail")
				})
				req := api.ListSchemaRequest{}
				req.Session = &api.Session{ID: "sessionid"}
				_, err := S.ListSchema(context.Background(), &req)
				Expect(err).Should(Equal(status.Error(codes.Internal, "Rows.Err fail")))
			})

			It("ListSchema should return empty result if the database has no schema", func() {
				mockSessionManager.EXPECT().GetSession("sessionid").Return(&Session{}, true)
				monkey.PatchInstanceMethod(reflect.TypeOf(&sql.DB{}), "Query", func(_ *sql.DB, _ string, _ ...interface{}) (*sql.Rows, error) {
					return &sql.Rows{}, nil
				})
				monkey.PatchInstanceMethod(reflect.TypeOf(&sql.Rows{}), "Next", func(_ *sql.Rows) bool {
					return false
				})
				monkey.PatchInstanceMethod(reflect.TypeOf(&sql.Rows{}), "Close", func(_ *sql.Rows) error {
					return nil
				})
				monkey.PatchInstanceMethod(reflect.TypeOf(&sql.Rows{}), "Err", func(_ *sql.Rows) error {
					return nil
				})
				req := api.ListSchemaRequest{}
				req.Session = &api.Session{ID: "sessionid"}
				actualschemas, err := S.ListSchema(context.Background(), &req)
				Expect(err).Should(BeNil())
				Expect(actualschemas.Schemas).Should(BeEmpty())
			})

			It("ListSchema should connects DB", func() {
				nextCnt := 0
				scanCnt := 0
				schemas := [][2]string{
					[2]string{"schema1", "owner1"},
					[2]string{"schema2", "owner2"},
				}
				monkey.PatchInstanceMethod(reflect.TypeOf(&sql.Rows{}), "Scan", func(_ *sql.Rows, dest ...interface{}) error {
					for i := 0; i < 2; i++ {
						switch token := dest[i].(type) {
						case *string:
							*token = schemas[scanCnt][i]
						}
					}
					scanCnt++
					return nil
				})
				monkey.PatchInstanceMethod(reflect.TypeOf(&sql.Rows{}), "Close", func(_ *sql.Rows) error {
					return nil
				})
				monkey.PatchInstanceMethod(reflect.TypeOf(&sql.Rows{}), "Next", func(_ *sql.Rows) bool {
					nextCnt++
					if nextCnt > 2 {
						return false
					}
					return true
				})
				monkey.PatchInstanceMethod(reflect.TypeOf(&sql.DB{}), "Query", func(_ *sql.DB, _ string, _ ...interface{}) (*sql.Rows, error) {
					return &sql.Rows{}, nil
				})
				mockSessionManager.EXPECT().GetSession("sessionid").Return(&Session{}, true)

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
			It("ListTable should fail if session is empty", func() {
				req := api.ListTableRequest{}
				_, err := S.ListTable(context.Background(), &req)
				Expect(err).Should(Equal(status.Error(codes.InvalidArgument, "Empty session")))
			})

			It("ListTable should fail if sessioin id is empty", func() {
				mockSessionManager.EXPECT().GetSession("").Return(nil, false)
				req := api.ListTableRequest{}
				req.Session = &api.Session{ID: ""}
				_, err := S.ListTable(context.Background(), &req)
				Expect(err).Should(Equal(status.Error(codes.Internal, fmt.Sprintf("session not exists,sessionID:%s", req.Session.ID))))
			})

			It("ListTable should fail if GetSession failed", func() {
				mockSessionManager.EXPECT().GetSession("sessionid").Return(nil, false)
				req := api.ListTableRequest{}
				req.Session = &api.Session{ID: "sessionid"}
				_, err := S.ListTable(context.Background(), &req)
				Expect(err).Should(Equal(status.Error(codes.Internal, fmt.Sprintf("session not exists,sessionID:%s", req.Session.ID))))
			})

			It("ListTable should fail if DB.Query failed", func() {
				mockSessionManager.EXPECT().GetSession("sessionid").Return(&Session{}, true)
				monkey.PatchInstanceMethod(reflect.TypeOf(&sql.DB{}), "Query", func(_ *sql.DB, _ string, _ ...interface{}) (*sql.Rows, error) {
					return nil, fmt.Errorf("query fail")
				})
				req := api.ListTableRequest{}
				req.Session = &api.Session{ID: "sessionid"}
				_, err := S.ListTable(context.Background(), &req)
				Expect(err).Should(Equal(status.Error(codes.Internal, "query fail")))
			})

			It("ListTable should fail if Rows.Scan failed", func() {
				mockSessionManager.EXPECT().GetSession("sessionid").Return(&Session{}, true)
				monkey.PatchInstanceMethod(reflect.TypeOf(&sql.DB{}), "Query", func(_ *sql.DB, _ string, _ ...interface{}) (*sql.Rows, error) {
					return &sql.Rows{}, nil
				})
				monkey.PatchInstanceMethod(reflect.TypeOf(&sql.Rows{}), "Scan", func(_ *sql.Rows, _ ...interface{}) error {
					return fmt.Errorf("scan fail")
				})
				monkey.PatchInstanceMethod(reflect.TypeOf(&sql.Rows{}), "Next", func(_ *sql.Rows) bool {
					return true
				})
				monkey.PatchInstanceMethod(reflect.TypeOf(&sql.Rows{}), "Close", func(_ *sql.Rows) error {
					return nil
				})
				req := api.ListTableRequest{}
				req.Session = &api.Session{ID: "sessionid"}
				_, err := S.ListTable(context.Background(), &req)
				Expect(err).Should(Equal(status.Error(codes.Internal, "scan fail")))
			})

			It("ListTable should fail if Rows.Err failed", func() {
				mockSessionManager.EXPECT().GetSession("sessionid").Return(&Session{}, true)
				monkey.PatchInstanceMethod(reflect.TypeOf(&sql.DB{}), "Query", func(_ *sql.DB, _ string, _ ...interface{}) (*sql.Rows, error) {
					return &sql.Rows{}, nil
				})
				monkey.PatchInstanceMethod(reflect.TypeOf(&sql.Rows{}), "Next", func(_ *sql.Rows) bool {
					return false
				})
				closeCalled := 0
				monkey.PatchInstanceMethod(reflect.TypeOf(&sql.Rows{}), "Close", func(_ *sql.Rows) error {
					closeCalled++
					return nil
				})
				monkey.PatchInstanceMethod(reflect.TypeOf(&sql.Rows{}), "Err", func(_ *sql.Rows) error {
					return fmt.Errorf("Rows.Err fail")
				})
				req := api.ListTableRequest{}
				req.Session = &api.Session{ID: "sessionid"}
				_, err := S.ListTable(context.Background(), &req)
				Expect(closeCalled).Should(Equal(1))
				Expect(err).Should(Equal(status.Error(codes.Internal, "Rows.Err fail")))
			})

			It("ListTable should return empty result if the schema has no table", func() {
				mockSessionManager.EXPECT().GetSession("sessionid").Return(&Session{}, true)
				monkey.PatchInstanceMethod(reflect.TypeOf(&sql.DB{}), "Query", func(_ *sql.DB, _ string, _ ...interface{}) (*sql.Rows, error) {
					return &sql.Rows{}, nil
				})
				monkey.PatchInstanceMethod(reflect.TypeOf(&sql.Rows{}), "Next", func(_ *sql.Rows) bool {
					return false
				})
				closeCalled := 0
				monkey.PatchInstanceMethod(reflect.TypeOf(&sql.Rows{}), "Close", func(_ *sql.Rows) error {
					closeCalled++
					return nil
				})
				monkey.PatchInstanceMethod(reflect.TypeOf(&sql.Rows{}), "Err", func(_ *sql.Rows) error {
					return nil
				})
				req := api.ListTableRequest{}
				req.Session = &api.Session{ID: "sessionid"}
				actualtables, err := S.ListTable(context.Background(), &req)
				Expect(err).Should(BeNil())
				Expect(actualtables.Tables).Should(BeEmpty())
				Expect(closeCalled).Should(Equal(1))
			})

			It("ListTable should connects DB", func() {
				nextCnt := 0
				scanCnt := 0
				tables := [][2]string{
					[2]string{"table1", "table"},
					[2]string{"table2", "view"},
					[2]string{"table3", "index"},
					[2]string{"table4", "sequence"},
					[2]string{"table5", "special"},
					[2]string{"table6", "aaaaa"},
				}
				monkey.PatchInstanceMethod(reflect.TypeOf(&sql.Rows{}), "Scan", func(_ *sql.Rows, dest ...interface{}) error {
					for i := 0; i < 2; i++ {
						switch token := dest[i].(type) {
						case *string:
							*token = tables[scanCnt][i]
						}
					}
					scanCnt++
					return nil
				})

				closeCalled := 0
				monkey.PatchInstanceMethod(reflect.TypeOf(&sql.Rows{}), "Close", func(_ *sql.Rows) error {
					closeCalled++
					return nil
				})
				monkey.PatchInstanceMethod(reflect.TypeOf(&sql.Rows{}), "Next", func(_ *sql.Rows) bool {
					nextCnt++
					if nextCnt > len(tables) {
						return false
					}
					return true
				})
				var queryParams string
				monkey.PatchInstanceMethod(reflect.TypeOf(&sql.DB{}), "Query", func(_ *sql.DB, _ string, params ...interface{}) (*sql.Rows, error) {
					if len(params) == 1 {
						v, ok := params[0].(string)
						if ok {
							queryParams = v
						}
					}
					return &sql.Rows{}, nil
				})
				mockSessionManager.EXPECT().GetSession("sessionid").Return(&Session{}, true)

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
				Expect(queryParams).Should(Equal("public"))
				Expect(closeCalled).Should(Equal(1))

				closeCalled = 0
				req.Schema = "test"
				mockSessionManager.EXPECT().GetSession("sessionid").Return(&Session{}, true)
				actualtables, err = S.ListTable(context.Background(), &req)
				Expect(err).Should(BeNil())
				Expect(queryParams).Should(Equal(req.Schema))
				Expect(closeCalled).Should(Equal(1))
			})
		})
	})

	Describe("checkTableName test case", func() {
		It("checkTableName should fail if table name is not in correct form", func() {
			_, err := checkTableName("", nil)
			Expect(err).Should(Equal(fmt.Errorf("TableName is required")))
			_, err = checkTableName("a", nil)
			Expect(err).Should(Equal(fmt.Errorf("TableName should in the form of Schema.Table")))
			_, err = checkTableName("a.b.c", nil)
			Expect(err).Should(Equal(fmt.Errorf("TableName should in the form of Schema.Table")))
		})

		It("checkTableName should fail if db.Query failed", func() {
			monkey.PatchInstanceMethod(reflect.TypeOf(&sql.DB{}), "Query", func(_ *sql.DB, _ string, _ ...interface{}) (*sql.Rows, error) {
				return nil, fmt.Errorf("query fail")
			})
			_, err := checkTableName("schema.table", &sql.DB{})
			Expect(err).Should(Equal(fmt.Errorf("query fail")))
		})

		It("checkTableName should fail is db.Query return empty rows", func() {
			monkey.PatchInstanceMethod(reflect.TypeOf(&sql.DB{}), "Query", func(_ *sql.DB, _ string, _ ...interface{}) (*sql.Rows, error) {
				return &sql.Rows{}, nil
			})
			monkey.PatchInstanceMethod(reflect.TypeOf(&sql.Rows{}), "Next", func(_ *sql.Rows) bool {
				return false
			})
			monkey.PatchInstanceMethod(reflect.TypeOf(&sql.Rows{}), "Close", func(_ *sql.Rows) error {
				return nil
			})
			ok, err := checkTableName("schema.table", &sql.DB{})
			Expect(ok).Should(BeFalse())
			Expect(err).Should(BeNil())
			//Expect(err).Should(Equal(fmt.Errorf("Table not found: schema.table")))
		})

		It("checkTableName return nil when succeed", func() {
			monkey.PatchInstanceMethod(reflect.TypeOf(&sql.DB{}), "Query", func(_ *sql.DB, _ string, _ ...interface{}) (*sql.Rows, error) {
				return &sql.Rows{}, nil
			})
			monkey.PatchInstanceMethod(reflect.TypeOf(&sql.Rows{}), "Next", func(_ *sql.Rows) bool {
				return true
			})
			monkey.PatchInstanceMethod(reflect.TypeOf(&sql.Rows{}), "Close", func(_ *sql.Rows) error {
				return nil
			})
			_, err := checkTableName("schema.table", &sql.DB{})
			Expect(err).Should(BeNil())
		})
	})

	Describe("Describe table test suite", func() {
		Context("Describe table", func() {
			It("DescribeTable should fail if session is empty", func() {
				req := api.DescribeTableRequest{}
				_, err := S.DescribeTable(context.Background(), &req)
				Expect(err).Should(Equal(status.Error(codes.InvalidArgument, "Empty session")))
			})

			It("DescribeTable should fail if sessioin id is empty", func() {
				mockSessionManager.EXPECT().GetSession("").Return(nil, false)
				req := api.DescribeTableRequest{}
				req.Session = &api.Session{ID: ""}
				_, err := S.DescribeTable(context.Background(), &req)
				Expect(err).Should(Equal(status.Error(codes.Internal, fmt.Sprintf("session not exists,sessionID:%s", req.Session.ID))))
			})

			It("DescribeTable should fail if GetSession failed", func() {
				mockSessionManager.EXPECT().GetSession("sessionid").Return(nil, false)
				req := api.DescribeTableRequest{}
				req.Session = &api.Session{ID: "sessionid"}
				_, err := S.DescribeTable(context.Background(), &req)
				Expect(err).Should(Equal(status.Error(codes.Internal, fmt.Sprintf("session not exists,sessionID:%s", req.Session.ID))))
			})

			It("DescribeTable should fail if TableName is not in form of Schema.Table", func() {
				mockSessionManager.EXPECT().GetSession("sessionid").Return(&Session{}, true)
				req := api.DescribeTableRequest{}
				req.Session = &api.Session{ID: "sessionid"}
				req.TableName = "aaaa"
				_, err := S.DescribeTable(context.Background(), &req)
				Expect(err).Should(Equal(status.Error(codes.Internal, "TableName should in the form of Schema.Table")))
			})

			It("DescribeTable should fail if DB.Query failed", func() {
				mockSessionManager.EXPECT().GetSession("sessionid").Return(&Session{}, true)
				monkey.PatchInstanceMethod(reflect.TypeOf(&sql.DB{}), "Query", func(_ *sql.DB, _ string, _ ...interface{}) (*sql.Rows, error) {
					return nil, fmt.Errorf("query fail")
				})
				monkey.Patch(checkTableName, func(_ string, _ *sql.DB) (bool, error) {
					return true, nil
				})
				req := api.DescribeTableRequest{}
				req.Session = &api.Session{ID: "sessionid"}
				_, err := S.DescribeTable(context.Background(), &req)
				Expect(err).Should(Equal(status.Error(codes.Internal, "query fail")))
			})

			It("DescribeTable should fail if check table failed", func() {
				mockSessionManager.EXPECT().GetSession("sessionid").Return(&Session{}, true)
				monkey.Patch(checkTableName, func(_ string, _ *sql.DB) (bool, error) {
					return false, nil
				})
				req := api.DescribeTableRequest{}
				req.TableName = "notexist"
				req.Session = &api.Session{ID: "sessionid"}
				_, err := S.DescribeTable(context.Background(), &req)
				Expect(err).Should(Equal(status.Error(codes.InvalidArgument, "Table not found: "+req.TableName)))
			})

			It("DescribeTable should fail if table doesn't exist", func() {
				mockSessionManager.EXPECT().GetSession("sessionid").Return(&Session{}, true)
				monkey.PatchInstanceMethod(reflect.TypeOf(&sql.DB{}), "Query", func(_ *sql.DB, _ string, _ ...interface{}) (*sql.Rows, error) {
					return nil, fmt.Errorf("table doesn't exist")
				})
				monkey.Patch(checkTableName, func(_ string, _ *sql.DB) (bool, error) {
					return true, nil
				})
				req := api.DescribeTableRequest{}
				req.TableName = "notexist"
				req.Session = &api.Session{ID: "sessionid"}
				_, err := S.DescribeTable(context.Background(), &req)
				Expect(err).Should(Equal(status.Error(codes.Internal, "table doesn't exist")))
			})

			It("DescribeTable should fail if Rows.ColumnTypes failed", func() {
				mockSessionManager.EXPECT().GetSession("sessionid").Return(&Session{}, true)
				monkey.PatchInstanceMethod(reflect.TypeOf(&sql.DB{}), "Query", func(_ *sql.DB, _ string, _ ...interface{}) (*sql.Rows, error) {
					return &sql.Rows{}, nil
				})

				monkey.PatchInstanceMethod(reflect.TypeOf(&sql.Rows{}), "Close", func(_ *sql.Rows) error {
					return nil
				})
				monkey.PatchInstanceMethod(reflect.TypeOf(&sql.Rows{}), "ColumnTypes", func(_ *sql.Rows) ([]*sql.ColumnType, error) {
					return nil, fmt.Errorf("Rows.ColumnTypes fail")
				})
				monkey.Patch(checkTableName, func(_ string, _ *sql.DB) (bool, error) {
					return true, nil
				})
				req := api.DescribeTableRequest{}
				req.Session = &api.Session{ID: "sessionid"}
				_, err := S.DescribeTable(context.Background(), &req)
				Expect(err).Should(Equal(status.Error(codes.Internal, "Rows.ColumnTypes fail")))
			})

			It("DescribeTable should return column name and type if table exist", func() {
				mockSessionManager.EXPECT().GetSession("sessionid").Return(&Session{}, true)
				monkey.PatchInstanceMethod(reflect.TypeOf(&sql.DB{}), "Query", func(_ *sql.DB, _ string, _ ...interface{}) (*sql.Rows, error) {
					return &sql.Rows{}, nil
				})

				monkey.PatchInstanceMethod(reflect.TypeOf(&sql.Rows{}), "Close", func(_ *sql.Rows) error {
					return nil
				})
				monkey.PatchInstanceMethod(reflect.TypeOf(&sql.Rows{}), "Err", func(_ *sql.Rows) error {
					return nil
				})

				c1 := &sql.ColumnType{}
				c2 := &sql.ColumnType{}

				monkey.PatchInstanceMethod(reflect.TypeOf(&sql.Rows{}), "ColumnTypes", func(_ *sql.Rows) ([]*sql.ColumnType, error) {
					return []*sql.ColumnType{c1, c2}, nil
				})

				monkey.PatchInstanceMethod(reflect.TypeOf(&sql.ColumnType{}), "Name", func(c *sql.ColumnType) string {
					if c == c1 {
						return "column1"
					}
					if c == c2 {
						return "column2"
					}
					return ""
				})

				monkey.PatchInstanceMethod(reflect.TypeOf(&sql.ColumnType{}), "DatabaseTypeName", func(c *sql.ColumnType) string {
					if c == c1 {
						return "type1"
					}
					if c == c2 {
						return "type2"
					}
					return ""
				})

				monkey.PatchInstanceMethod(reflect.TypeOf(&sql.ColumnType{}), "Length", func(c *sql.ColumnType) (int64, bool) {
					if c == c1 {
						return 0, false
					}
					if c == c2 {
						return 10, true
					}
					return 0, false
				})

				monkey.PatchInstanceMethod(reflect.TypeOf(&sql.ColumnType{}), "DecimalSize", func(c *sql.ColumnType) (int64, int64, bool) {
					if c == c1 {
						return 0, 0, false
					}
					if c == c2 {
						return 10, 8, true
					}
					return 0, 0, false
				})

				monkey.PatchInstanceMethod(reflect.TypeOf(&sql.ColumnType{}), "Nullable", func(c *sql.ColumnType) (bool, bool) {
					if c == c1 {
						return false, false
					}
					if c == c2 {
						return true, true
					}
					return false, false
				})
				monkey.Patch(checkTableName, func(_ string, _ *sql.DB) (bool, error) {
					return true, nil
				})
				req := api.DescribeTableRequest{}
				req.Session = &api.Session{ID: "sessionid"}
				columns, err := S.DescribeTable(context.Background(), &req)
				Expect(err).Should(BeNil())
				Expect(columns.Columns[0].Name).Should(Equal("column1"))
				Expect(columns.Columns[1].Name).Should(Equal("column2"))
				Expect(columns.Columns[0].DatabaseType).Should(Equal("type1"))
				Expect(columns.Columns[1].DatabaseType).Should(Equal("type2"))
				Expect(columns.Columns[0].HasLength).Should(Equal(false))
				Expect(columns.Columns[0].Length).Should(Equal(int64(0)))
				Expect(columns.Columns[1].HasLength).Should(Equal(true))
				Expect(columns.Columns[1].Length).Should(Equal(int64(10)))
				Expect(columns.Columns[0].HasPrecisionScale).Should(Equal(false))
				Expect(columns.Columns[0].Precision).Should(Equal(int64(0)))
				Expect(columns.Columns[0].Scale).Should(Equal(int64(0)))
				Expect(columns.Columns[1].HasPrecisionScale).Should(Equal(true))
				Expect(columns.Columns[1].Precision).Should(Equal(int64(10)))
				Expect(columns.Columns[1].Scale).Should(Equal(int64(8)))
				Expect(columns.Columns[0].HasNullable).Should(Equal(false))
				Expect(columns.Columns[0].Nullable).Should(Equal(false))
				Expect(columns.Columns[1].HasNullable).Should(Equal(true))
				Expect(columns.Columns[1].Nullable).Should(Equal(true))
			})

			It("DescribeTable should fail if Rows.Err failed", func() {
				mockSessionManager.EXPECT().GetSession("sessionid").Return(&Session{}, true)
				monkey.PatchInstanceMethod(reflect.TypeOf(&sql.DB{}), "Query", func(_ *sql.DB, _ string, _ ...interface{}) (*sql.Rows, error) {
					return &sql.Rows{}, nil
				})

				monkey.PatchInstanceMethod(reflect.TypeOf(&sql.Rows{}), "Close", func(_ *sql.Rows) error {
					return nil
				})
				c1 := &sql.ColumnType{}
				c2 := &sql.ColumnType{}

				monkey.PatchInstanceMethod(reflect.TypeOf(&sql.Rows{}), "ColumnTypes", func(_ *sql.Rows) ([]*sql.ColumnType, error) {
					return []*sql.ColumnType{c1, c2}, nil
				})

				monkey.PatchInstanceMethod(reflect.TypeOf(&sql.Rows{}), "Err", func(_ *sql.Rows) error {
					return fmt.Errorf("Rows.Err fail")
				})
				monkey.Patch(checkTableName, func(_ string, _ *sql.DB) (bool, error) {
					return true, nil
				})
				req := api.DescribeTableRequest{}
				req.Session = &api.Session{ID: "sessionid"}
				_, err := S.DescribeTable(context.Background(), &req)
				Expect(err).Should(Equal(status.Error(codes.Internal, "Rows.Err fail")))
			})
		})
	})

	Describe("Test Open func test suite", func() {
		It("Open should fail if session is empty", func() {
			monkey.Patch(getSessionByID, func(_ *api.Session) (*Session, error) {
				return nil, fmt.Errorf("getSessionByID error")
			})
			req := api.OpenRequest{}
			_, err := S.Open(context.Background(), &req)
			Expect(err).Should(Equal(status.Error(codes.InvalidArgument, "getSessionByID error")))
		})
		It("Open should fail if session is busy", func() {
			monkey.Patch(getSessionByID, func(_ *api.Session) (*Session, error) {
				return &Session{DB: &sql.DB{}, busy: 1}, nil
			})

			monkey.Patch(checkTableName, func(_ string, _ *sql.DB) (bool, error) {
				return true, nil
			})

			request := &api.OpenRequest{
				Session:   &api.Session{ID: "mock1"},
				TableName: "a.b",
			}
			empty, err := S.Open(context.Background(), request)
			Expect(empty).Should(BeNil())
			Expect(err).Should(Equal(status.Error(codes.Internal, "Session is busy")))
		})

		It("Open should fail if internal table check err", func() {
			monkey.Patch(getSessionByID, func(_ *api.Session) (*Session, error) {
				return &Session{DB: &sql.DB{}}, nil
			})
			monkey.Patch(checkTableName, func(name string, _ *sql.DB) (bool, error) {
				return false, fmt.Errorf("mock err")
			})
			request := &api.OpenRequest{
				Session:   &api.Session{ID: "mock2"},
				TableName: "a.b",
			}
			_, err := S.Open(context.Background(), request)
			Expect(err).Should(Equal(status.Error(codes.Internal, "mock err")))
		})

		It("Open should fail if table does not exist", func() {
			monkey.Patch(getSessionByID, func(_ *api.Session) (*Session, error) {
				return &Session{DB: &sql.DB{}}, nil
			})
			monkey.Patch(checkTableName, func(name string, _ *sql.DB) (bool, error) {
				return false, nil
			})
			request := &api.OpenRequest{
				Session:   &api.Session{ID: "mock2"},
				TableName: "a.b",
			}
			_, err := S.Open(context.Background(), request)
			Expect(err).Should(Equal(status.Error(codes.InvalidArgument, "Table not found: "+request.TableName)))
		})

		It("Open should fail if internal table check err for ext table", func() {
			monkey.Patch(getSessionByID, func(_ *api.Session) (*Session, error) {
				return &Session{DB: &sql.DB{}}, nil
			})
			monkey.Patch(checkTableName, func(name string, _ *sql.DB) (bool, error) {
				if name == "a.b" {
					return true, nil
				}
				return false, fmt.Errorf("mock err")
			})
			request := &api.OpenRequest{
				Session:   &api.Session{ID: "mock2"},
				TableName: "a.b",
			}
			_, err := S.Open(context.Background(), request)
			Expect(err).Should(Equal(status.Error(codes.Internal, "mock err")))
		})

		It("Open should create ext table if not already exist, and db query error", func() {
			monkey.Patch(getSessionByID, func(_ *api.Session) (*Session, error) {
				return &Session{DB: &sql.DB{}}, nil
			})
			monkey.Patch(checkTableName, func(name string, _ *sql.DB) (bool, error) {
				if name == "a.b" {
					return true, nil
				}
				return false, nil
			})
			monkey.PatchInstanceMethod(reflect.TypeOf(&sql.DB{}), "Exec", func(_ *sql.DB, query string, args ...interface{}) (sql.Result, error) {
				return nil, fmt.Errorf("db exec err")
			})
			request := &api.OpenRequest{
				Session:   &api.Session{ID: "mock2"},
				TableName: "a.b",
			}
			_, err := S.Open(context.Background(), request)
			Expect(err).Should(Equal(status.Error(codes.Internal, "db exec err")))
		})

		It("Open should create ext table if not already exist", func() {
			monkey.Patch(getSessionByID, func(_ *api.Session) (*Session, error) {
				return &Session{DB: &sql.DB{}}, nil
			})
			monkey.Patch(checkTableName, func(name string, _ *sql.DB) (bool, error) {
				if name == "a.b" {
					return true, nil
				}
				return false, nil
			})
			execCalled := false
			monkey.PatchInstanceMethod(reflect.TypeOf(&sql.DB{}), "Exec", func(_ *sql.DB, query string, args ...interface{}) (sql.Result, error) {
				execCalled = true
				return nil, nil
			})
			request := &api.OpenRequest{
				Session:   &api.Session{ID: "mock2"},
				TableName: "a.b",
			}
			monkey.Patch(asyncExecInsert, func(_, _ string, _ chan<- error, _ *sql.DB) {})
			mockSessionManager.EXPECT().RegisterChannel("a.b_w_ext", nil).Return(nil)
			_, err := S.Open(context.Background(), request)
			Expect(err).Should(BeNil())
			Expect(execCalled).Should(BeTrue())

		})

		It("Open should not create ext table if already exist", func() {
			monkey.Patch(getSessionByID, func(_ *api.Session) (*Session, error) {
				return &Session{DB: &sql.DB{}}, nil
			})
			monkey.Patch(checkTableName, func(name string, _ *sql.DB) (bool, error) {
				if name == "a.b" {
					return true, nil
				}
				return true, nil
			})

			request := &api.OpenRequest{
				Session:   &api.Session{ID: "mock2"},
				TableName: "a.b",
			}
			monkey.Patch(asyncExecInsert, func(_, _ string, _ chan<- error, _ *sql.DB) {})
			mockSessionManager.EXPECT().RegisterChannel("a.b_w_ext", nil).Return(nil)
			_, err := S.Open(context.Background(), request)
			Expect(err).Should(BeNil())
		})
	})

	/*
		Describe("Test Write func test suite", func() {
			It("Write Succeed No Data", func() {
				mockGpssWriterServer.EXPECT().Recv().Return(&api.WriteData{}, io.EOF)
				dataChannel := make(chan []byte)
				statusChannel := make(chan error)
				monkey.Patch(getSessionByID, func(_ *api.Session) (*Session, error) {
					return &Session{DB: &sql.DB{}, status: nil, DataChannel: dataChannel, StatusChannel: statusChannel}, nil
				})
				mockGpssWriterServer.EXPECT().SendAndClose(&google_protobuf2.Empty{})
				err := S.Write(mockGpssWriterServer)
				Expect(err).Should(BeNil())
			})
			It("Write Succeed One Data", func() {
				statusChannel := make(chan error)
				dataChannel := make(chan []byte)
				mockGpssWriterServer.EXPECT().Recv().Return(&api.WriteData{Data: []*api.Row{&api.Row{}}}, nil)
				mockGpssWriterServer.EXPECT().Recv().Return(&api.WriteData{}, io.EOF)
				mockGpssWriterServer.EXPECT().SendAndClose(&google_protobuf2.Empty{})
				monkey.Patch(getSessionByID, func(_ *api.Session) (*Session, error) {
					return &Session{DB: &sql.DB{}, status: nil, DataChannel: dataChannel, StatusChannel: statusChannel}, nil
				})
				monkey.Patch(proto.Marshal, func(_ proto.Message) ([]byte, error) {
					return []byte{0x1, 0x2}, nil
				})

				var data []byte
				go func() {
					data = <-dataChannel
					statusChannel <- nil
				}()

				err := S.Write(mockGpssWriterServer)
				Expect(err).Should(BeNil())
				Expect(data).Should(Equal([]byte{0x1, 0x2}))
			})
			It("Write Succeed Multi Data", func() {
				statusChannel := make(chan error)
				dataChannel := make(chan []byte)
				row1 := &api.Row{}
				row2 := &api.Row{}
				row3 := &api.Row{}
				mockGpssWriterServer.EXPECT().Recv().Return(&api.WriteData{Data: []*api.Row{row1, row2}}, nil)
				mockGpssWriterServer.EXPECT().Recv().Return(&api.WriteData{Data: []*api.Row{row3}}, nil)
				mockGpssWriterServer.EXPECT().Recv().Return(&api.WriteData{}, io.EOF)
				mockGpssWriterServer.EXPECT().SendAndClose(&google_protobuf2.Empty{})
				monkey.Patch(getSessionByID, func(_ *api.Session) (*Session, error) {
					return &Session{DB: &sql.DB{}, status: nil, DataChannel: dataChannel, StatusChannel: statusChannel}, nil
				})
				monkey.Patch(proto.Marshal, func(row proto.Message) ([]byte, error) {
					switch row {
					case row1:
						return []byte{0x1, 0x2}, nil
					case row2:
						return []byte{0x3, 0x4, 0x5}, nil
					default:
						return []byte{0x6}, nil
					}
				})
				var data1, data2, data3 []byte
				go func() {
					data1 = <-dataChannel
					data2 = <-dataChannel
					data3 = <-dataChannel
					statusChannel <- nil
				}()

				err := S.Write(mockGpssWriterServer)
				Expect(err).Should(BeNil())
				Expect(data1).Should(Equal([]byte{0x1, 0x2}))
				Expect(data2).Should(Equal([]byte{0x3, 0x4, 0x5}))
				Expect(data3).Should(Equal([]byte{0x6}))
			})
			It("Write Succeed No Data", func() {
				mockGpssWriterServer.EXPECT().Recv().Return(&api.WriteData{}, io.EOF)
				mockGpssWriterServer.EXPECT().SendAndClose(&google_protobuf2.Empty{}).Return(nil)
				err := S.Write(mockGpssWriterServer)
				Expect(err).Should(BeNil())
			})
			It("Write Failed due to grpc request err", func() {
				mockGpssWriterServer.EXPECT().Recv().Return(nil, fmt.Errorf("receive error"))
				err := S.Write(mockGpssWriterServer)
				Expect(err).Should(Equal(status.Error(codes.Internal, "receive error")))
			})
			It("Write Failed due to getSessionById err", func() {
				mockGpssWriterServer.EXPECT().Recv().Return(&api.WriteData{}, nil)
				monkey.Patch(getSessionByID, func(_ *api.Session) (*Session, error) {
					return nil, fmt.Errorf("get session fail")
				})
				err := S.Write(mockGpssWriterServer)
				Expect(err).Should(Equal(status.Error(codes.InvalidArgument, "get session fail")))
			})
			It("Write Failed due to gpdb err when a error has been raisen", func() {
				mockGpssWriterServer.EXPECT().Recv().Return(&api.WriteData{}, nil)
				monkey.Patch(getSessionByID, func(_ *api.Session) (*Session, error) {
					return &Session{status: fmt.Errorf("mock err")}, nil
				})
				err := S.Write(mockGpssWriterServer)
				Expect(err).Should(Equal(status.Error(codes.InvalidArgument, "mock err")))
			})
			It("Write Failed due to gpdb err and send through channel", func() {
				statusChannel := make(chan error)
				dataChannel := make(chan []byte)
				data := []*api.Row{&api.Row{}}
				mockGpssWriterServer.EXPECT().Recv().Return(&api.WriteData{Data: data}, nil)
				monkey.Patch(getSessionByID, func(_ *api.Session) (*Session, error) {
					return &Session{StatusChannel: statusChannel, DataChannel: dataChannel}, nil
				})
				go func() {
					statusChannel <- fmt.Errorf("status err")
				}()
				err := S.Write(mockGpssWriterServer)
				Expect(err).Should(Equal(status.Error(codes.Internal, "status err")))
			})
			It("Write Failed due to row data Marshaling err", func() {
				statusChannel := make(chan error)
				dataChannel := make(chan []byte)
				mockGpssWriterServer.EXPECT().Recv().Return(&api.WriteData{Data: []*api.Row{&api.Row{}}}, nil)
				monkey.Patch(getSessionByID, func(_ *api.Session) (*Session, error) {
					return &Session{StatusChannel: statusChannel, DataChannel: dataChannel}, nil
				})
				monkey.Patch(proto.Marshal, func(_ proto.Message) ([]byte, error) {
					return nil, fmt.Errorf("marshal err")
				})
				go func() {
					statusChannel <- nil
				}()
				err := S.Write(mockGpssWriterServer)
				Expect(err).Should(Equal(status.Error(codes.Internal, "marshal err")))
			})
		})
	*/
})
