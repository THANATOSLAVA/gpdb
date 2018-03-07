package controller

import (
	"database/sql"
	"fmt"
	"reflect"
	"strings"

	gomock "github.com/golang/mock/gomock"
	"github.com/golang/protobuf/proto"
	protobuf "github.com/golang/protobuf/ptypes/empty"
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

	Describe("checkTableName test suite", func() {
		It("checkTableName should fail if table name is not in correct form", func() {
			_, err := checkTableName("", "", nil)
			Expect(err).Should(Equal(fmt.Errorf("SchemaName is required")))
			_, err = checkTableName("public", "", nil)
			Expect(err).Should(Equal(fmt.Errorf("TableName is required")))
		})

		It("checkTableName should fail if db.Query failed", func() {
			monkey.PatchInstanceMethod(reflect.TypeOf(&sql.DB{}), "Query", func(_ *sql.DB, _ string, _ ...interface{}) (*sql.Rows, error) {
				return nil, fmt.Errorf("query fail")
			})
			_, err := checkTableName("schema", "table", &sql.DB{})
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
			ok, err := checkTableName("schema", "table", &sql.DB{})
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
			_, err := checkTableName("schema", "table", &sql.DB{})
			Expect(err).Should(BeNil())
		})
	})

	Describe("describe table test suite", func() {
		It("DescribeTable should fail if DB.Query failed", func() {
			monkey.PatchInstanceMethod(reflect.TypeOf(&sql.DB{}), "Query", func(_ *sql.DB, _ string, _ ...interface{}) (*sql.Rows, error) {
				return nil, fmt.Errorf("query fail")
			})
			_, err := describeTable("tablename", &sql.DB{})
			Expect(err).Should(Equal(fmt.Errorf("query fail")))
		})

		It("describeTable should fail if Rows.ColumnTypes failed", func() {
			monkey.PatchInstanceMethod(reflect.TypeOf(&sql.DB{}), "Query", func(_ *sql.DB, _ string, _ ...interface{}) (*sql.Rows, error) {
				return &sql.Rows{}, nil
			})
			monkey.PatchInstanceMethod(reflect.TypeOf(&sql.Rows{}), "Close", func(_ *sql.Rows) error {
				return nil
			})
			monkey.PatchInstanceMethod(reflect.TypeOf(&sql.Rows{}), "ColumnTypes", func(_ *sql.Rows) ([]*sql.ColumnType, error) {
				return nil, fmt.Errorf("Rows.ColumnTypes fail")
			})
			_, err := describeTable("tablename", &sql.DB{})
			Expect(err).Should(Equal(fmt.Errorf("Rows.ColumnTypes fail")))
		})

		It("describeTable should fail if Rows.Err failed", func() {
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
			_, err := describeTable("tablename", &sql.DB{})
			Expect(err).Should(Equal(fmt.Errorf("Rows.Err fail")))
		})

		It("describeTable normal case", func() {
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
				return nil
			})
			columnsTypes, err := describeTable("tablename", &sql.DB{})
			Expect(err).Should(BeNil())
			Expect(len(columnsTypes)).Should(Equal(2))
		})
	})

	Describe("Describe table test suite", func() {
		Context("Describe table", func() {
			It("DescribeTable should fail if GetSession failed", func() {
				monkey.Patch(getSessionByID, func(_ *api.Session) (*Session, error) {
					return nil, fmt.Errorf("get session fail")
				})
				req := api.DescribeTableRequest{}
				req.Session = &api.Session{ID: "sessionid"}
				_, err := S.DescribeTable(context.Background(), &req)
				Expect(err).Should(Equal(fmt.Errorf("get session fail")))
			})

			It("DescribeTable should fail if check table failed", func() {
				monkey.Patch(getSessionByID, func(_ *api.Session) (*Session, error) {
					return &Session{}, nil
				})
				monkey.Patch(checkTableName, func(_, _ string, _ *sql.DB) (bool, error) {
					return false, fmt.Errorf("query fail")
				})
				req := api.DescribeTableRequest{}
				req.TableName = "notexist"
				req.Session = &api.Session{ID: "sessionid"}
				_, err := S.DescribeTable(context.Background(), &req)
				Expect(err).Should(Equal(status.Error(codes.Internal, "query fail")))
			})

			It("DescribeTable should fail if table doesn't exist", func() {
				monkey.Patch(getSessionByID, func(_ *api.Session) (*Session, error) {
					return &Session{}, nil
				})
				monkey.Patch(checkTableName, func(_, _ string, _ *sql.DB) (bool, error) {
					return false, nil
				})
				req := api.DescribeTableRequest{}
				req.TableName = "notexist"
				req.Session = &api.Session{ID: "sessionid"}
				_, err := S.DescribeTable(context.Background(), &req)
				Expect(err).Should(Equal(status.Error(codes.InvalidArgument, fmt.Sprintf("Table not found: %s", req.TableName))))
			})

			It("DescribeTable should fail if describeTable fail", func() {
				monkey.Patch(getSessionByID, func(_ *api.Session) (*Session, error) {
					return &Session{}, nil
				})
				monkey.Patch(checkTableName, func(_, _ string, _ *sql.DB) (bool, error) {
					return true, nil
				})
				monkey.Patch(describeTable, func(_ string, _ *sql.DB) ([]*sql.ColumnType, error) {
					return nil, fmt.Errorf("describe table fail")
				})
				req := api.DescribeTableRequest{}
				req.TableName = "talbe"
				req.Session = &api.Session{ID: "sessionid"}
				_, err := S.DescribeTable(context.Background(), &req)
				Expect(err).Should(Equal(status.Error(codes.Internal, "describe table fail")))
			})

			It("DescribeTable normal case", func() {
				mockSessionManager.EXPECT().GetSession("sessionid").Return(&Session{}, true)
				c1 := &sql.ColumnType{}
				c2 := &sql.ColumnType{}
				monkey.Patch(describeTable, func(_ string, _ *sql.DB) ([]*sql.ColumnType, error) {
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
				monkey.Patch(checkTableName, func(_, _ string, _ *sql.DB) (bool, error) {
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

	Describe("checkExtTableColumns test suite", func() {
		BeforeEach(func() {
			col1 := &sql.ColumnType{}
			col2 := &sql.ColumnType{}
			col3 := &sql.ColumnType{}
			monkey.Patch(describeTable, func(_ string, _ *sql.DB) ([]*sql.ColumnType, error) {
				return []*sql.ColumnType{col1, col2, col3}, nil
			})
			monkey.PatchInstanceMethod(reflect.TypeOf(&sql.ColumnType{}), "Name", func(c *sql.ColumnType) string {
				switch c {
				case col1:
					return "col1"
				case col2:
					return "col2"
				case col3:
					return "col3"
				}
				return ""
			})
		})
		It("Get table columns fail", func() {
			monkey.Patch(describeTable, func(_ string, _ *sql.DB) ([]*sql.ColumnType, error) {
				return nil, fmt.Errorf("error")
			})
			request := &api.OpenRequest{
				TableName: "table",
			}
			err := checkExtTableColumns(request, nil)
			Expect(err).Should(Equal(fmt.Errorf("error")))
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
			err := checkExtTableColumns(request, nil)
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
			err := checkExtTableColumns(request, nil)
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
			err := checkExtTableColumns(request, nil)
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
			err = checkExtTableColumns(request, nil)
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
			err = checkExtTableColumns(request, nil)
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
			err := checkExtTableColumns(request, nil)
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
			err = checkExtTableColumns(request, nil)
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
			err = checkExtTableColumns(request, nil)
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
			err = checkExtTableColumns(request, nil)
			Expect(err).Should(Equal(fmt.Errorf("Missing column col4")))
		})
	})

	Describe("Test Open func test suite", func() {
		It("Open should fail if checkOpenParameters fail", func() {
			monkey.Patch(checkOpenParameters, func(_ *api.OpenRequest) error {
				return fmt.Errorf("check fail")
			})

			empty, err := S.Open(context.Background(), &api.OpenRequest{})
			Expect(empty).Should(BeNil())
			Expect(err).Should(Equal(status.Error(codes.InvalidArgument, "check fail")))
		})

		It("Open should fail if session is empty", func() {
			monkey.Patch(checkOpenParameters, func(_ *api.OpenRequest) error {
				return nil
			})
			req := api.OpenRequest{}
			_, err := S.Open(context.Background(), &req)
			Expect(err).Should(Equal(status.Error(codes.InvalidArgument, "Empty session")))
		})

		It("Open should fail if session.Prepare fail", func() {
			monkey.Patch(getSessionByID, func(_ *api.Session) (*Session, error) {
				return &Session{}, nil
			})
			monkey.PatchInstanceMethod(reflect.TypeOf(&Session{}), "Prepare", func(_ *Session) bool { return false })

			request := &api.OpenRequest{
				Session:    &api.Session{ID: "mock1"},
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
			monkey.Patch(getSessionByID, func(_ *api.Session) (*Session, error) {
				return &Session{DB: &sql.DB{}}, nil
			})
			monkey.PatchInstanceMethod(reflect.TypeOf(&Session{}), "Prepare", func(_ *Session) bool { return true })
			monkey.Patch(checkTableName, func(_, _ string, _ *sql.DB) (bool, error) {
				return false, fmt.Errorf("mock err")
			})
			request := &api.OpenRequest{
				Session:    &api.Session{ID: "mock2"},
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
			monkey.Patch(getSessionByID, func(_ *api.Session) (*Session, error) {
				return &Session{DB: &sql.DB{}}, nil
			})
			monkey.PatchInstanceMethod(reflect.TypeOf(&Session{}), "Prepare", func(_ *Session) bool { return true })
			monkey.Patch(checkTableName, func(_, _ string, _ *sql.DB) (bool, error) {
				return false, nil
			})
			request := &api.OpenRequest{
				Session:    &api.Session{ID: "mock2"},
				SchemaName: "a",
				TableName:  "b",
				Option: &api.OpenRequest_InsertOption{
					InsertOption: &api.InsertOption{
						InsertColumns: []string{"a"},
					},
				},
			}
			_, err := S.Open(context.Background(), request)
			Expect(err).Should(Equal(status.Error(codes.InvalidArgument, "Table not found: "+request.TableName)))
		})

		It("Open should fail if some columns not exists in ext table", func() {
			monkey.Patch(getSessionByID, func(_ *api.Session) (*Session, error) {
				return &Session{DB: &sql.DB{}}, nil
			})
			monkey.PatchInstanceMethod(reflect.TypeOf(&Session{}), "Prepare", func(_ *Session) bool { return true })
			monkey.Patch(checkTableName, func(_, _ string, _ *sql.DB) (bool, error) { return true, nil })
			monkey.Patch(checkExtTableColumns, func(_ *api.OpenRequest, _ *sql.DB) error { return fmt.Errorf("Some column not exists in dsttable") })

			request := &api.OpenRequest{
				Session:    &api.Session{ID: "mock2"},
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

		It("Open should create ext table if not exists, and db query error", func() {
			monkey.Patch(checkOpenParameters, func(_ *api.OpenRequest) error { return nil })
			monkey.Patch(getSessionByID, func(_ *api.Session) (*Session, error) {
				return &Session{DB: &sql.DB{}}, nil
			})
			monkey.PatchInstanceMethod(reflect.TypeOf(&Session{}), "Prepare", func(_ *Session) bool { return true })
			monkey.Patch(checkTableName, func(schema, table string, _ *sql.DB) (bool, error) {
				if schema == "a" && table == "b" {
					return true, nil
				}
				return true, fmt.Errorf("db fail")
			})
			monkey.Patch(checkExtTableColumns, func(_ *api.OpenRequest, _ *sql.DB) error { return nil })
			request := &api.OpenRequest{
				Session:    &api.Session{ID: "mock2"},
				SchemaName: "a",
				TableName:  "b",
				Option: &api.OpenRequest_InsertOption{
					InsertOption: &api.InsertOption{
						InsertColumns: []string{"a"},
					},
				},
			}
			_, err := S.Open(context.Background(), request)
			Expect(err).Should(Equal(status.Error(codes.Internal, "db fail")))
		})

		It("Open should create ext table if not exists", func() {
			monkey.Patch(getSessionByID, func(_ *api.Session) (*Session, error) {
				return &Session{DB: &sql.DB{}}, nil
			})
			monkey.PatchInstanceMethod(reflect.TypeOf(&Session{}), "Prepare", func(_ *Session) bool { return true })
			monkey.Patch(checkTableName, func(schema, table string, _ *sql.DB) (bool, error) {
				if schema == "a" && table == "b" {
					return true, nil
				}
				return false, nil
			})
			monkey.Patch(checkExtTableColumns, func(_ *api.OpenRequest, _ *sql.DB) error { return nil })

			execCalled := false
			monkey.PatchInstanceMethod(reflect.TypeOf(&sql.DB{}), "Exec", func(_ *sql.DB, query string, args ...interface{}) (sql.Result, error) {
				execCalled = true
				return nil, nil
			})
			request := &api.OpenRequest{
				Session:    &api.Session{ID: "mock2"},
				SchemaName: "a",
				TableName:  "b",
				Option: &api.OpenRequest_InsertOption{
					InsertOption: &api.InsertOption{
						InsertColumns: []string{"a"},
					},
				},
			}
			monkey.Patch(asyncExecInsert, func(_, _ string, _ []string, _ *Session) {})

			mockSessionManager.EXPECT().RegisterChannel(`"a"."gpssext_92eb5ffee6ae2fec3ad71c777531578f"`, nil).Return(nil)

			_, err := S.Open(context.Background(), request)
			Expect(err).Should(BeNil())
			Expect(execCalled).Should(BeTrue())
		})

		It("Open should create ext table if not exists, but failed", func() {
			monkey.Patch(getSessionByID, func(_ *api.Session) (*Session, error) {
				return &Session{DB: &sql.DB{}}, nil
			})
			monkey.PatchInstanceMethod(reflect.TypeOf(&Session{}), "Prepare", func(_ *Session) bool { return true })
			monkey.Patch(checkTableName, func(schema, table string, _ *sql.DB) (bool, error) {
				if schema == "a" && table == "b" {
					return true, nil
				}
				return false, nil
			})
			monkey.Patch(checkExtTableColumns, func(_ *api.OpenRequest, _ *sql.DB) error { return nil })

			monkey.PatchInstanceMethod(reflect.TypeOf(&sql.DB{}), "Exec", func(_ *sql.DB, query string, args ...interface{}) (sql.Result, error) {
				return nil, fmt.Errorf("create table fail")
			})
			request := &api.OpenRequest{
				Session:    &api.Session{ID: "mock2"},
				SchemaName: "a",
				TableName:  "b",
				Option: &api.OpenRequest_InsertOption{
					InsertOption: &api.InsertOption{
						InsertColumns: []string{"a"},
					},
				},
			}
			monkey.Patch(asyncExecInsert, func(_, _ string, _ []string, _ *Session) {})

			_, err := S.Open(context.Background(), request)
			Expect(err).Should(Equal(status.Error(codes.Internal, "create table fail")))
		})

		It("Open should create ext table if not exists, with errorlimit", func() {
			monkey.Patch(getSessionByID, func(_ *api.Session) (*Session, error) {
				return &Session{DB: &sql.DB{}}, nil
			})
			monkey.PatchInstanceMethod(reflect.TypeOf(&Session{}), "Prepare", func(_ *Session) bool { return true })
			monkey.Patch(checkTableName, func(schema, table string, _ *sql.DB) (bool, error) {
				if schema == "a" && table == "b" {
					return true, nil
				}
				return false, nil
			})
			monkey.Patch(checkExtTableColumns, func(_ *api.OpenRequest, _ *sql.DB) error { return nil })

			var execCalled bool
			var request *api.OpenRequest
			errorLimitCount := false
			errorLimitPercent := false
			monkey.PatchInstanceMethod(reflect.TypeOf(&sql.DB{}), "Exec", func(_ *sql.DB, query string, args ...interface{}) (sql.Result, error) {
				execCalled = true
				if strings.Index(query, "LOG ERRORS SEGMENT REJECT LIMIT 1000 ROWS") != -1 {
					errorLimitCount = true
				}
				if strings.Index(query, "LOG ERRORS SEGMENT REJECT LIMIT 30 PERCENT") != -1 {
					errorLimitPercent = true
				}
				return nil, nil
			})
			//error limit count
			execCalled = false
			request = &api.OpenRequest{
				Session:    &api.Session{ID: "mock2"},
				SchemaName: "a",
				TableName:  "b",
				Option: &api.OpenRequest_InsertOption{
					InsertOption: &api.InsertOption{
						InsertColumns:        []string{"a"},
						ErrorLimitCount:      int64(1000),
						ErrorLimitPercentage: int32(30),
					},
				},
			}
			monkey.Patch(asyncExecInsert, func(_, _ string, _ []string, _ *Session) {})
			mockSessionManager.EXPECT().RegisterChannel(`"a"."gpssext_1f74ef00756ef76efecaf0d639fbaa8c"`, nil).Return(nil)
			_, err := S.Open(context.Background(), request)
			Expect(err).Should(BeNil())
			Expect(execCalled).Should(BeTrue())
			Expect(errorLimitCount).Should(BeTrue())

			//error limit percent
			execCalled = false
			request = &api.OpenRequest{
				Session:    &api.Session{ID: "mock2"},
				SchemaName: "a",
				TableName:  "b",
				Option: &api.OpenRequest_InsertOption{
					InsertOption: &api.InsertOption{
						InsertColumns:        []string{"a"},
						ErrorLimitCount:      int64(0),
						ErrorLimitPercentage: int32(30),
					},
				},
			}
			monkey.Patch(asyncExecInsert, func(_, _ string, _ []string, _ *Session) {})
			mockSessionManager.EXPECT().RegisterChannel(`"a"."gpssext_6f96b853ba716afe5416f9480ee49fb8"`, nil).Return(nil)
			_, err = S.Open(context.Background(), request)
			Expect(err).Should(BeNil())
			Expect(execCalled).Should(BeTrue())
			Expect(errorLimitCount).Should(BeTrue())
		})

		It("Open insert operation", func() {
			monkey.Patch(checkOpenParameters, func(_ *api.OpenRequest) error { return nil })
			monkey.Patch(getSessionByID, func(_ *api.Session) (*Session, error) {
				return &Session{DB: &sql.DB{}}, nil
			})
			monkey.PatchInstanceMethod(reflect.TypeOf(&Session{}), "Prepare", func(_ *Session) bool { return true })
			monkey.Patch(checkTableName, func(schema, table string, _ *sql.DB) (bool, error) { return true, nil })
			monkey.Patch(checkExtTableColumns, func(_ *api.OpenRequest, _ *sql.DB) error { return nil })
			insertCalled := false
			monkey.Patch(asyncExecInsert, func(_, _ string, _ []string, _ *Session) { insertCalled = true })
			mockSessionManager.EXPECT().RegisterChannel(`"a"."gpssext_92eb5ffee6ae2fec3ad71c777531578f"`, nil).Return(nil)

			request := &api.OpenRequest{
				Session:    &api.Session{ID: "mock2"},
				SchemaName: "a",
				TableName:  "b",
				Option: &api.OpenRequest_InsertOption{
					InsertOption: &api.InsertOption{
						InsertColumns: []string{"a"},
					},
				},
			}
			_, err := S.Open(context.Background(), request)
			Expect(err).Should(BeNil())
			Expect(insertCalled).Should(BeTrue())
		})

		It("Open update operation", func() {
			monkey.Patch(checkOpenParameters, func(_ *api.OpenRequest) error { return nil })
			monkey.Patch(getSessionByID, func(_ *api.Session) (*Session, error) {
				return &Session{DB: &sql.DB{}}, nil
			})
			monkey.PatchInstanceMethod(reflect.TypeOf(&Session{}), "Prepare", func(_ *Session) bool { return true })
			monkey.Patch(checkTableName, func(schema, table string, _ *sql.DB) (bool, error) { return true, nil })
			monkey.Patch(checkExtTableColumns, func(_ *api.OpenRequest, _ *sql.DB) error { return nil })
			updateCalled := false
			monkey.Patch(asyncExecUpdate, func(_, _ string, _, _ []string, _ string, _ *Session) { updateCalled = true })
			mockSessionManager.EXPECT().RegisterChannel(`"a"."gpssext_92eb5ffee6ae2fec3ad71c777531578f"`, nil).Return(nil)

			request := &api.OpenRequest{
				Session:    &api.Session{ID: "mock2"},
				SchemaName: "a",
				TableName:  "b",
				Option: &api.OpenRequest_UpdateOption{
					UpdateOption: &api.UpdateOption{
						MatchColumns:  []string{"a"},
						UpdateColumns: []string{"b"},
					},
				},
			}
			_, err := S.Open(context.Background(), request)
			Expect(err).Should(BeNil())
			Expect(updateCalled).Should(BeTrue())
		})

		It("Open insert staging schema", func() {
			session := &Session{DB: &sql.DB{}}
			monkey.Patch(checkOpenParameters, func(_ *api.OpenRequest) error { return nil })
			monkey.Patch(getSessionByID, func(_ *api.Session) (*Session, error) {
				return session, nil
			})
			monkey.PatchInstanceMethod(reflect.TypeOf(&Session{}), "Prepare", func(_ *Session) bool { return true })
			dstTableCheck := false
			extTableCheck := false
			monkey.Patch(checkTableName, func(schema, table string, _ *sql.DB) (bool, error) {
				if schema == "a" && table == "b" {
					dstTableCheck = true
				}
				if schema == "external" && table == "gpssext_92eb5ffee6ae2fec3ad71c777531578f" {
					extTableCheck = true
				}
				return true, nil
			})
			monkey.Patch(checkExtTableColumns, func(_ *api.OpenRequest, _ *sql.DB) error { return nil })
			insertCalled := false
			monkey.Patch(asyncExecInsert, func(_, _ string, _ []string, _ *Session) { insertCalled = true })
			mockSessionManager.EXPECT().RegisterChannel(`"external"."gpssext_92eb5ffee6ae2fec3ad71c777531578f"`, nil).Return(nil)

			request := &api.OpenRequest{
				Session:       &api.Session{ID: "mock2"},
				SchemaName:    "a",
				TableName:     "b",
				StagingSchema: "external",
				Option: &api.OpenRequest_InsertOption{
					InsertOption: &api.InsertOption{
						InsertColumns: []string{"a"},
					},
				},
			}
			_, err := S.Open(context.Background(), request)
			Expect(err).Should(BeNil())
			Expect(insertCalled).Should(BeTrue())
			Expect(dstTableCheck).Should(BeTrue())
			Expect(extTableCheck).Should(BeTrue())
		})

		It("Open update staging schema", func() {
			session := &Session{DB: &sql.DB{}}
			monkey.Patch(checkOpenParameters, func(_ *api.OpenRequest) error { return nil })
			monkey.Patch(getSessionByID, func(_ *api.Session) (*Session, error) {
				return session, nil
			})
			monkey.PatchInstanceMethod(reflect.TypeOf(&Session{}), "Prepare", func(_ *Session) bool { return true })
			dstTableCheck := false
			extTableCheck := false
			monkey.Patch(checkTableName, func(schema, table string, _ *sql.DB) (bool, error) {
				if schema == "a" && table == "b" {
					dstTableCheck = true
				}
				if schema == "external" && table == "gpssext_92eb5ffee6ae2fec3ad71c777531578f" {
					extTableCheck = true
				}
				return true, nil
			})
			monkey.Patch(checkExtTableColumns, func(_ *api.OpenRequest, _ *sql.DB) error { return nil })
			updateCalled := false
			monkey.Patch(asyncExecUpdate, func(_, _ string, _, _ []string, _ string, _ *Session) { updateCalled = true })
			mockSessionManager.EXPECT().RegisterChannel(`"external"."gpssext_92eb5ffee6ae2fec3ad71c777531578f"`, nil).Return(nil)

			request := &api.OpenRequest{
				Session:       &api.Session{ID: "mock2"},
				SchemaName:    "a",
				TableName:     "b",
				StagingSchema: "external",
				Option: &api.OpenRequest_UpdateOption{
					UpdateOption: &api.UpdateOption{
						MatchColumns:  []string{"a"},
						UpdateColumns: []string{"b"},
					},
				},
			}
			_, err := S.Open(context.Background(), request)
			Expect(err).Should(BeNil())
			Expect(updateCalled).Should(BeTrue())
			Expect(dstTableCheck).Should(BeTrue())
			Expect(extTableCheck).Should(BeTrue())
		})
	})

	Describe("Close func test suite", func() {
		It("Close fail if Session is Empty", func() {
			ret, err := S.Close(context.Background(), &api.CloseRequest{})
			Expect(ret).Should(BeNil())
			Expect(err).Should(Equal(status.Error(codes.InvalidArgument, "Empty session")))
		})

		It("Close failed when StatusChannel has err message", func() {
			sess := &Session{}
			monkey.Patch(getSessionByID, func(_ *api.Session) (*Session, error) {
				return sess, nil
			})
			sess.Prepare()
			sess.StatusChannel <- fmt.Errorf("mock err")
			ret, err := S.Close(context.Background(), &api.CloseRequest{})

			Expect(ret).Should(BeNil())
			Expect(err).Should(Equal(fmt.Errorf("mock err")))
		})
		It("Close succeed when StatusChannel without err message", func() {
			sess := &Session{}
			monkey.Patch(getSessionByID, func(_ *api.Session) (*Session, error) {
				return sess, nil
			})
			sess.Prepare()
			sess.StatusChannel <- nil
			sess.affectedRows = 90
			sess.dataCount = 100

			ret, err := S.Close(context.Background(), &api.CloseRequest{})

			Expect(ret).Should(Equal(&api.TransferStats{SuccessCount: 90, ErrorCount: 10}))
			Expect(err).Should(BeNil())
		})
	})

	Describe("Test Write func test suite", func() {
		It("Write faile due to Session Empty", func() {
			ret, err := S.Write(context.Background(), &api.WriteRequest{})
			Expect(ret).Should(BeNil())
			Expect(err).Should(Equal(status.Error(codes.InvalidArgument, "Empty session")))

		})

		It("Write faile due to Rows Empty", func() {
			monkey.Patch(getSessionByID, func(_ *api.Session) (*Session, error) {
				return &Session{}, nil
			})
			ret, err := S.Write(context.Background(), &api.WriteRequest{Session: &api.Session{ID: "session"}})
			Expect(ret).Should(BeNil())
			Expect(err).Should(Equal(status.Error(codes.InvalidArgument, "Request Rows Empty")))

		})

		It("Write failed when err is received from StatusChannel", func() {
			row1 := &api.RowData{}
			row2 := &api.RowData{}
			sess := &Session{}
			sess.Prepare()
			monkey.Patch(getSessionByID, func(_ *api.Session) (*Session, error) {
				return sess, nil
			})
			monkey.Patch(proto.Marshal, func(_ proto.Message) ([]byte, error) {
				return []byte{0x1, 0x2}, nil
			})
			go func() {
				for _ = range sess.DataChannel {
				}
			}()
			sess.StatusChannel <- fmt.Errorf("channel err")
			ret, err := S.Write(context.Background(), &api.WriteRequest{Rows: []*api.RowData{row1, row2}})
			Expect(ret).Should(BeNil())
			Expect(err).Should(Equal(status.Error(codes.Internal, "channel err")))
			Expect(sess.Finish()).Should(BeNil())
		})

		It("Write reject because INSERT query early finish", func() {
			row1 := &api.RowData{}
			row2 := &api.RowData{}
			sess := &Session{}
			sess.Prepare()
			monkey.Patch(getSessionByID, func(_ *api.Session) (*Session, error) {
				return sess, nil
			})
			monkey.Patch(proto.Marshal, func(_ proto.Message) ([]byte, error) {
				return nil, nil
			})
			go func() {
				for _ = range sess.DataChannel {
				}
			}()
			sess.StatusChannel <- nil
			ret, err := S.Write(context.Background(), &api.WriteRequest{Rows: []*api.RowData{row1, row2}})
			Expect(ret).Should(Equal(&protobuf.Empty{}))
			Expect(err).Should(BeNil())
			Expect(<-sess.StatusChannel).Should(BeNil())
			Expect(sess.Finish()).Should(BeNil())
		})

		It("Write succeed", func() {
			row1 := &api.RowData{Data: []byte{0x1, 0x2, 0x3}}
			sess := &Session{}
			sess.Prepare()
			monkey.Patch(getSessionByID, func(_ *api.Session) (*Session, error) {
				return sess, nil
			})
			var data [][]byte
			go func() {
				for data = range sess.DataChannel {
				}
			}()
			//sess.StatusChannel <- nil
			ret, err := S.Write(context.Background(), &api.WriteRequest{Rows: []*api.RowData{row1}})
			Expect(sess.Finish()).Should(BeNil())
			Expect(ret).Should(Equal(&protobuf.Empty{}))
			Expect(err).Should(BeNil())
			Expect(data[0]).Should(Equal([]byte{0x1, 0x2, 0x3}))
			//Expect(<-sess.StatusChannel).Should(BeNil())

		})

		It("Write reject", func() {
			row1 := &api.RowData{Data: []byte{0x1, 0x2, 0x3}}
			sess := &Session{}
			sess.Prepare()
			monkey.Patch(getSessionByID, func(_ *api.Session) (*Session, error) {
				return sess, nil
			})
			sess.StatusChannel <- nil
			ret, err := S.Write(context.Background(), &api.WriteRequest{Rows: []*api.RowData{row1}})
			Expect(ret).Should(Equal(&protobuf.Empty{}))
			Expect(err).Should(BeNil())
			Expect((<-sess.DataChannel)[0]).Should(Equal([]byte{0x1, 0x2, 0x3}))
			//Expect(<-sess.StatusChannel).Should(BeNil())
			Expect(sess.Finish()).Should(BeNil())

		})

	})

	Describe("Test generateUpdateSQL functions", func() {
		It("Single match column, single update column", func() {
			q := generateUpdateSQL("table", `"public"."exttable"`, []string{"m"}, []string{"u"}, "")
			Expect(q).Should(Equal(`UPDATE "table" SET "u" = ext."u" FROM "public"."exttable" ext WHERE "table"."m" = ext."m"`))
		})

		It("Multiple match columns, multiple update columns", func() {
			q := generateUpdateSQL("table", `"public"."exttable"`, []string{"m1", "m2"}, []string{"u1", "u2"}, "")
			Expect(q).Should(Equal(`UPDATE "table" SET "u1" = ext."u1","u2" = ext."u2" FROM "public"."exttable" ext WHERE "table"."m1" = ext."m1" AND "table"."m2" = ext."m2"`))
		})

		It("With condition", func() {
			q := generateUpdateSQL("table", `"public"."exttable"`, []string{"m"}, []string{"u"}, "1 = 1")
			Expect(q).Should(Equal(`UPDATE "table" SET "u" = ext."u" FROM "public"."exttable" ext WHERE "table"."m" = ext."m" AND (1 = 1)`))
		})

		It("Special char in table name, columns", func() {
			q := generateUpdateSQL("ta\"ble", `"public"."exttable"`, []string{"m\""}, []string{"\"u"}, "")
			Expect(q).Should(Equal(`UPDATE "ta""ble" SET """u" = ext."""u" FROM "public"."exttable" ext WHERE "ta""ble"."m""" = ext."m"""`))
		})
	})

	Describe("Test checkOpenParameters functions", func() {
		It("No option", func() {
			request := &api.OpenRequest{}
			err := checkOpenParameters(request)
			Expect(err.Error()).Should(Equal("Option not provided"))
		})

		It("Insert, no InsertColumns", func() {
			request := &api.OpenRequest{
				Option: &api.OpenRequest_InsertOption{
					InsertOption: &api.InsertOption{},
				},
			}
			err := checkOpenParameters(request)
			Expect(err.Error()).Should(Equal("InsertColumns not provided"))
		})

		It("Update, no match column", func() {
			request := &api.OpenRequest{
				Option: &api.OpenRequest_UpdateOption{
					UpdateOption: &api.UpdateOption{},
				},
			}
			err := checkOpenParameters(request)
			Expect(err.Error()).Should(Equal("MatchColumns not provided"))
		})

		It("Update, no update column", func() {
			request := &api.OpenRequest{
				Option: &api.OpenRequest_UpdateOption{
					UpdateOption: &api.UpdateOption{
						MatchColumns: []string{"a"},
					},
				},
			}
			err := checkOpenParameters(request)
			Expect(err.Error()).Should(Equal("UpdateColumns not provided"))
		})
	})
})
