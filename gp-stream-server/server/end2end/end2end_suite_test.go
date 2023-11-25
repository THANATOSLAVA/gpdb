package end2end_test

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc/credentials/insecure"

	//nolint:staticcheck
	"github.com/golang/protobuf/proto"
	google_protobuf "github.com/golang/protobuf/ptypes/timestamp"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/common"
	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
	"github.com/pivotal/gp-stream-server/utils/db"
	"github.com/pivotal/gp-stream-server/utils/testhelper"
	"github.com/pkg/errors"
	"google.golang.org/grpc"
)

func TestEnd2end(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "End2end Suite")
}

var gpssPath = "../../gpss"
var _ = BeforeSuite(func() {
	SetUp()
	//StartGpss(gpssPath)
})

var _ = AfterSuite(func() {
	Clean()
})

var _ = Describe("gpss end to end integration tests", func() {
	BeforeEach(func() {
		StartGpss(gpssPath)
	})
	AfterEach(func() {
		if GpssProcess != nil {
			_ = GpssProcess.Kill()
			_, _ = GpssProcess.Wait()
		}
	})
	Describe("MERGE tests", func() {
		BeforeEach(func() {
			testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS tbl_int2;")
		})
		It("Merge table twice, reuse ext and tmp table", func() {
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_int2(c1 int, c2 int);")

			request := &api.OpenRequest{
				SchemaName: "public",
				TableName:  "tbl_int2",
				Option: &api.OpenRequest_MergeOption{
					MergeOption: &api.MergeOption{
						InsertColumns: []string{"c1", "c2"},
						UpdateColumns: []string{"c2"},
						MatchColumns:  []string{"c1"},
					}},
			}

			session, err := ConnectGpss(request)
			Expect(err).Should(BeNil())

			WriteInt32Row(session, []int32{1, 11})
			WriteInt32Row(session, []int32{2, 22})
			WriteInt32Row(session, []int32{3, 33})
			err = DisConnectGpss(session)
			Expect(err).Should(BeNil())

			session, err = ConnectGpss(request)
			Expect(err).Should(BeNil())

			WriteInt32Row(session, []int32{1, 111})
			WriteInt32Row(session, []int32{4, 4444})
			_ = DisConnectGpss(session)

			type queryResult struct {
				C1 int
				C2 int
			}
			s := make([]queryResult, 0)
			_ = TestdbConn.Select(&s, "SELECT c1,c2 FROM tbl_int2 ORDER BY c1")
			Expect(len(s)).To(Equal(4))

			Expect(s[0].C2).To(Equal(111))
			Expect(s[1].C2).To(Equal(22))
			Expect(s[2].C2).To(Equal(33))
			Expect(s[3].C2).To(Equal(4444))
		})
	})
	Describe("INSERT tests", func() {
		BeforeEach(func() {
			testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS tbl_int;")
			testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS tbl_int_ts;")
			testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS stats_table;")
		})
		It("Insert timestamp type with non UTC timezone", func() {
			t := time.Now()
			z, off := t.Zone()
			Expect(z).NotTo(Equal("UTC"))
			Expect(off).NotTo(Equal(0))
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_int_ts(c1 int, c2 timestamp);")
			sess, err := ConnectGpss(&api.OpenRequest{
				SchemaName: "public",
				TableName:  "tbl_int_ts",
				Option: &api.OpenRequest_InsertOption{
					InsertOption: &api.InsertOption{
						InsertColumns: []string{"c1", "c2"},
					}},
			})
			Expect(err).To(BeNil())

			WriteGeneral(sess, 1, t)
			_ = DisConnectGpss(sess)

			result := make([]time.Time, 0)
			err = TestdbConn.Select(&result, "SELECT c2 from tbl_int_ts")
			Expect(err).To(BeNil())
			Expect(len(result)).To(Equal(1))

			_, off2 := result[0].Zone()
			Expect(off2).To(Equal(0))

			// Only compare unix seconds, as nano parts are truncated
			Expect(result[0].Unix()).To(Equal(t.Unix()))
		})

		It("Insert with truncate table", func() {
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_int(c1 int);")
			testhelper.AssertQueryRuns(TestdbConn, "INSERT INTO tbl_int values(1)")

			request := &api.OpenRequest{
				SchemaName: "public",
				TableName:  "tbl_int",
				Option: &api.OpenRequest_InsertOption{
					InsertOption: &api.InsertOption{
						InsertColumns: []string{"c1"},
						TruncateTable: true,
					}},
			}
			session, err := ConnectGpss(request)
			Expect(err).Should(BeNil())

			value := int32(15432)
			WriteInt32(session, value)

			err = DisConnectGpss(session)
			Expect(err).Should(BeNil())

			result := make([]int, 0)
			_ = TestdbConn.Select(&result, "SELECT count(*) from tbl_int where c1=$1", value)
			Expect(result[0]).To(Equal(1))

			result = make([]int, 0)
			_ = TestdbConn.Select(&result, "SELECT count(*) from tbl_int where c1=1")
			Expect(result[0]).To(Equal(0))
		})

		It("preSQL and postSQL should be executed in one same transaction", func() {
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_int(c1 int);")
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE stats_table(id int, c1 timestamp, c2 text);")

			msg1 := "request by test case"
			msg2 := "insert table tbl_int"
			preID := 1
			postID := 2
			request := &api.OpenRequest{
				SchemaName: "public",
				TableName:  "tbl_int",
				PreSQL: fmt.Sprintf(`Insert into stats_table values (%d, now(), '%s');
				 		 Insert into stats_table values (%d, now(), '%s');`, preID, msg1, preID, msg2),
				PostSQL: fmt.Sprintf(`Insert into stats_table values (%d, now(), '%s');
				 		 Insert into stats_table values (%d, now(), '%s');`, postID, msg1, postID, msg2),

				Option: &api.OpenRequest_InsertOption{
					InsertOption: &api.InsertOption{
						InsertColumns: []string{"c1"},
						TruncateTable: false,
					}},
			}
			session, err := ConnectGpss(request)
			Expect(err).Should(BeNil())

			value := int32(15432)
			WriteInt32(session, value)

			err = DisConnectGpss(session)
			Expect(err).Should(BeNil())

			result := make([]int, 0)
			err = TestdbConn.Select(&result, "SELECT count(*) from tbl_int where c1=$1", value)
			Expect(err).Should(BeNil())
			Expect(result[0]).To(Equal(1))

			type queryResult struct {
				Xmin int
				C1   string
				C2   string
			}
			s := make([]queryResult, 0)
			err = TestdbConn.Select(&s, "SELECT xmin, c1,c2 from stats_table where id=$1", preID)
			Expect(err).Should(BeNil())
			Expect(len(s)).To(Equal(2))
			Expect(s[0].C2).To(Equal(msg1))
			Expect(s[1].C2).To(Equal(msg2))
			Expect(s[0].Xmin).To(Equal(s[1].Xmin))

			s = make([]queryResult, 0)
			err = TestdbConn.Select(&s, "SELECT xmin, c1,c2 from stats_table where id=$1", postID)
			Expect(err).Should(BeNil())
			Expect(len(s)).To(Equal(2))
			Expect(s[0].C2).To(Equal(msg1))
			Expect(s[1].C2).To(Equal(msg2))
			Expect(s[0].Xmin).To(Equal(s[1].Xmin))
		})

		It("Open will error out when the PreSQL failed", func() {
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_int(c1 int);")

			request := &api.OpenRequest{
				SchemaName: "public",
				TableName:  "tbl_int",
				PreSQL:     `INSERT INTO tbl_int values(1); the 2nd query is invalid`,

				Option: &api.OpenRequest_InsertOption{
					InsertOption: &api.InsertOption{
						InsertColumns: []string{"c1"},
						TruncateTable: false,
					}},
			}
			session, err := ConnectGpss(request)
			Expect(strings.Contains(err.Error(), "gpss client failed to Open()"))
			Expect(session).Should(BeNil())
		})

		It("postSQL will not be executed if the load is failed", func() {
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_int(c1 smallint);")
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE stats_table(id int, c1 timestamp, c2 text);")

			msg1 := "request by test case"
			msg2 := "insert table tbl_int"
			preID := 1
			postID := 2
			request := &api.OpenRequest{
				SchemaName: "public",
				TableName:  "tbl_int",
				PreSQL: fmt.Sprintf(`Insert into stats_table values (%d, now(), '%s');
				 		 Insert into stats_table values (%d, now(), '%s');`, preID, msg1, preID, msg2),
				PostSQL: fmt.Sprintf(`Insert into stats_table values (%d, now(), '%s');
				 		 Insert into stats_table values (%d, now(), '%s');`, postID, msg1, postID, msg2),

				Option: &api.OpenRequest_InsertOption{
					InsertOption: &api.InsertOption{
						InsertColumns: []string{"c1"},
						TruncateTable: false,
					}},
			}
			session, err := ConnectGpss(request)
			Expect(err).Should(BeNil())

			// c1 is small int, insert an overflowed value
			value := int32(10000000)
			WriteInt32(session, value)

			err = DisConnectGpss(session)
			Expect(err).ShouldNot(BeNil())

			result := make([]int, 0)
			err = TestdbConn.Select(&result, "SELECT count(*) from tbl_int")
			Expect(err).Should(BeNil())
			Expect(len(result)).To(Equal(1))
			Expect(result[0]).To(Equal(0))

			result = make([]int, 0)
			err = TestdbConn.Select(&result, "SELECT count(*) from stats_table where id=$1", preID)
			Expect(err).Should(BeNil())
			Expect(len(result)).To(Equal(1))
			Expect(result[0]).To(Equal(2))

			result = make([]int, 0)
			err = TestdbConn.Select(&result, "SELECT count(*) from stats_table where id=$1", postID)
			Expect(err).Should(BeNil())
			Expect(len(result)).To(Equal(1))
			Expect(result[0]).To(Equal(0))
		})

		It("client should get error when postSQL failed ", func() {
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_int(c1 int);")
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE stats_table(id int, c1 timestamp, c2 text);")

			msg1 := "request by test case"
			msg2 := "insert table tbl_int"
			preID := 1
			postID := 2
			request := &api.OpenRequest{
				SchemaName: "public",
				TableName:  "tbl_int",
				PreSQL: fmt.Sprintf(`Insert into stats_table values (%d, now(), '%s');
				 		 Insert into stats_table values (%d, now(), '%s');`, preID, msg1, preID, msg2),
				PostSQL: fmt.Sprintf(`Insert into stats_table values (%d, now(), '%s');
				 		 the 2nd SQL is invalid;`, postID, msg1),

				Option: &api.OpenRequest_InsertOption{
					InsertOption: &api.InsertOption{
						InsertColumns: []string{"c1"},
						TruncateTable: false,
					}},
			}
			session, err := ConnectGpss(request)
			Expect(err).Should(BeNil())

			value := int32(10000)
			WriteInt32(session, value)

			err = DisConnectGpss(session)
			Expect(err).ShouldNot(BeNil())
			Expect(strings.Contains(err.Error(), "gpss client failed to Close()")).To(BeTrue())

			result := make([]int, 0)
			err = TestdbConn.Select(&result, "SELECT count(*) from tbl_int")
			Expect(err).Should(BeNil())
			Expect(len(result)).To(Equal(1))
			Expect(result[0]).To(Equal(1))

			result = make([]int, 0)
			err = TestdbConn.Select(&result, "SELECT count(*) from stats_table where id=$1", preID)
			Expect(err).Should(BeNil())
			Expect(len(result)).To(Equal(1))
			Expect(result[0]).To(Equal(2))

			result = make([]int, 0)
			err = TestdbConn.Select(&result, "SELECT count(*) from stats_table where id=$1", postID)
			Expect(err).Should(BeNil())
			Expect(len(result)).To(Equal(1))
			Expect(result[0]).To(Equal(0))
		})

		It("segment reject limit reached", func() {
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_int(c1 smallint);")

			request := &api.OpenRequest{
				SchemaName: "public",
				TableName:  "tbl_int",
				Option: &api.OpenRequest_InsertOption{
					InsertOption: &api.InsertOption{
						InsertColumns:   []string{"c1"},
						TruncateTable:   true,
						ErrorLimitCount: 4,
					}},
			}
			session, err := ConnectGpss(request)
			Expect(err).Should(BeNil())

			// c1 is small int, insert an overflowed value
			value := int32(10000000)
			WriteMultipleInt32(session, value, 4)

			_, err = GpssClient.Close(context.Background(), &api.CloseRequest{
				Session:      session,
				MaxErrorRows: -1,
			})
			Expect(err).NotTo(BeNil())
			_, err = GpssClient.Disconnect(context.Background(), session)
			Expect(err).NotTo(BeNil())
			Expect(err.Error()).To(ContainSubstring("Smallint overflow, v = 10000000"))

			result := make([]int, 0)
			err = TestdbConn.Select(&result, "SELECT count(*) from tbl_int")
			Expect(err).Should(BeNil())
			Expect(len(result)).To(Equal(1))
			Expect(result[0]).To(Equal(0))
		})

		It("load succeed with all error rows", func() {
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_int(c1 smallint);")

			request := &api.OpenRequest{
				SchemaName: "public",
				TableName:  "tbl_int",
				Option: &api.OpenRequest_InsertOption{
					InsertOption: &api.InsertOption{
						InsertColumns:   []string{"c1"},
						TruncateTable:   true,
						ErrorLimitCount: 20,
					}},
			}
			session, err := ConnectGpss(request)
			Expect(err).Should(BeNil())

			// c1 is small int, insert an overflowed value
			value := int32(10000000)
			WriteMultipleInt32(session, value, 10)
			WriteInt32(session, int32(1))

			stat, err := GpssClient.Close(context.Background(), &api.CloseRequest{
				Session:      session,
				MaxErrorRows: -1,
			})
			Expect(err).To(BeNil())
			_, err = GpssClient.Disconnect(context.Background(), session)
			Expect(err).To(BeNil())
			Expect(len(stat.ErrorRows)).To(Equal(10))
			Expect(stat.ErrorRows[0]).To(ContainSubstring("Smallint overflow, v = 10000000"))

			result := make([]int, 0)
			err = TestdbConn.Select(&result, "SELECT count(*) from tbl_int")
			Expect(err).Should(BeNil())
			Expect(len(result)).To(Equal(1))
			Expect(result[0]).To(Equal(1))
		})

		It("load succeed with limited error rows", func() {
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_int(c1 smallint);")

			request := &api.OpenRequest{
				SchemaName: "public",
				TableName:  "tbl_int",
				Option: &api.OpenRequest_InsertOption{
					InsertOption: &api.InsertOption{
						InsertColumns:   []string{"c1"},
						TruncateTable:   true,
						ErrorLimitCount: 20,
					}},
			}
			session, err := ConnectGpss(request)
			Expect(err).Should(BeNil())

			// c1 is small int, insert an overflowed value
			value := int32(10000000)
			WriteMultipleInt32(session, value, 10)
			WriteInt32(session, int32(1))

			stat, err := GpssClient.Close(context.Background(), &api.CloseRequest{
				Session:      session,
				MaxErrorRows: 3,
			})
			Expect(err).To(BeNil())
			_, err = GpssClient.Disconnect(context.Background(), session)
			Expect(err).To(BeNil())
			Expect(len(stat.ErrorRows)).To(Equal(3))
			Expect(stat.ErrorRows[0]).To(ContainSubstring("Smallint overflow, v = 10000000"))

			result := make([]int, 0)
			err = TestdbConn.Select(&result, "SELECT count(*) from tbl_int")
			Expect(err).Should(BeNil())
			Expect(len(result)).To(Equal(1))
			Expect(result[0]).To(Equal(1))
		})
	})
})

var protobufFmtSql = "../../protobuf_fmt/protobuf.sql"
var pghost string
var pgport int
var pgportStr string
var pguser string
var testdb = "testdb"
var GpssClient api.GpssClient
var GpssProcess *os.Process
var TestdbConn db.GPDBConnection

// FIXME
func WaitForGpssStarted() {
	// wait until gpss is fully started
	for {
		conn, err := net.Dial("tcp", "127.0.0.1:5000")
		if err == nil {
			conn.Close()
			break

		}
		fmt.Printf("WaitForGpssStarted got error: %v\n", err)
		time.Sleep(time.Millisecond * 100)
	}
}

func ConnectGpss(request *api.OpenRequest) (*api.Session, error) {
	session, err := GpssClient.Connect(context.Background(), &api.ConnectRequest{
		Host:     pghost,
		Port:     int32(pgport),
		Username: pguser,
		DB:       testdb,
	})
	if err != nil {
		return nil, errors.Errorf("gpss client failed to Connect(): %v", err)
	}

	request.Session = session

	_, err = GpssClient.Open(context.Background(), request)
	if err != nil {
		return nil, errors.Errorf("gpss client failed to Open(): %v", err)
	}

	return session, nil
}

func DisConnectGpss(session *api.Session) error {
	_, err := GpssClient.Close(context.Background(), &api.CloseRequest{
		Session: session,
	})
	if err != nil {
		return errors.Errorf("gpss client failed to Close(): %v", err)
	}

	_, err = GpssClient.Disconnect(context.Background(), session)
	if err != nil {
		return errors.Errorf("gpss client failed to Disconnect(): %v", err)
	}
	return nil
}

func WriteInt32Row(session *api.Session, data []int32) {
	values := make([]*api.DBValue, len(data))
	for i, v := range data {
		values[i] = &api.DBValue{
			DBType: &api.DBValue_Int32Value{
				Int32Value: v,
			},
		}
	}
	row := &api.Row{
		Columns: values,
	}

	rowdata, _ := proto.Marshal(row)
	_, _ = GpssClient.Write(context.Background(), &api.WriteRequest{
		Session: session,
		Rows: []*api.RowData{
			{
				Data: rowdata,
			},
		},
	})
}
func WriteInt32(session *api.Session, value int32) {
	row := &api.Row{
		Columns: []*api.DBValue{
			&api.DBValue{
				DBType: &api.DBValue_Int32Value{
					Int32Value: value,
				},
			},
		},
	}

	data, _ := proto.Marshal(row)
	_, _ = GpssClient.Write(context.Background(), &api.WriteRequest{
		Session: session,
		Rows: []*api.RowData{
			{
				Data: data,
			},
		},
	})
}

func WriteMultipleInt32(session *api.Session, value int32, count int) {
	row := &api.Row{
		Columns: []*api.DBValue{
			&api.DBValue{
				DBType: &api.DBValue_Int32Value{
					Int32Value: value,
				},
			},
		},
	}

	data, _ := proto.Marshal(row)
	req := &api.WriteRequest{
		Session: session,
	}
	for i := 0; i < count; i++ {
		req.Rows = append(req.Rows, &api.RowData{
			Data: data,
		})
	}
	_, _ = GpssClient.Write(context.Background(), req)
}

func WriteGeneral(session *api.Session, columns ...interface{}) {
	row := &api.Row{}
	for _, c := range columns {
		value := &api.DBValue{}
		switch v := c.(type) {
		case int:
			value.DBType = &api.DBValue_Int32Value{
				Int32Value: int32(v),
			}
		case time.Time:
			value.DBType = &api.DBValue_TimeStampValue{
				TimeStampValue: &google_protobuf.Timestamp{
					Seconds: v.Unix(),
					Nanos:   int32(v.Nanosecond()),
				},
			}
		}
		row.Columns = append(row.Columns, value)
	}

	data, _ := proto.Marshal(row)
	req := &api.WriteRequest{
		Session: session,
		Rows: []*api.RowData{
			{
				Data: data,
			},
		},
	}
	_, _ = GpssClient.Write(context.Background(), req)
}

func SetUp() {
	var err error
	pghost = os.Getenv("PGHOST")
	if pghost == "" {
		pghost = "localhost"
	}

	pguser = os.Getenv("PGUSER")
	if pguser == "" {
		pguser = "gpadmin"
	}

	pgportStr = os.Getenv("PGPORT")
	if pgportStr == "" {
		pgportStr = "15432"
	}
	pgport, err = strconv.Atoi(pgportStr)
	if err != nil {
		Fail("Invalid PGPORT")
	}

	_ = exec.Command("dropdb", "-h", pghost, "-U", pguser, "-p", pgportStr, "--if-exist", testdb).Run()
	if err = exec.Command("createdb", "-h", pghost, "-U", pguser, "-p", pgportStr, testdb).Run(); err != nil {
		Fail(fmt.Sprintf("Could not create testdb: %v", err))
	}

	cmd := exec.Command("psql", "-h", pghost, "-U", pguser, "-p", pgportStr, testdb, "-f", protobufFmtSql)
	output, _ := cmd.CombinedOutput()
	if strings.Contains(string(output), "ERROR") {
		Fail(fmt.Sprintf("Could not set protobuf: %v", output))
	}

	TestdbConn, err = db.OpenDBConn(context.Background(), db.NewDataSourceName(testdb, pguser, "", pghost, pgport, "end2end_suite"))
	if err != nil {
		Fail(fmt.Sprintf("Could not connect to database testdb: %v", err))
	}

	testhelper.AssertQueryRuns(TestdbConn, `CREATE EXTENSION IF NOT EXISTS gpss;`)

}

func StartGpss(GpssPath string) {

	// Start gpss
	cmd := exec.Command(GpssPath)
	if err := cmd.Start(); err != nil {
		Fail(fmt.Sprintf("Could not run gpss: %v", err))
	}
	WaitForGpssStarted()
	GpssProcess = cmd.Process

	// Start client
	config, err := common.GetConfig("")
	if err != nil {
		Fail(err.Error())
	}
	conn, err := grpc.Dial(config.GrpcAddress(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		Fail(fmt.Sprintf("Could not connect to gpss: %v", err))
	}
	GpssClient = api.NewGpssClient(conn)
}

func Clean() {
	if GpssProcess != nil {
		_ = GpssProcess.Kill()
	}

	if TestdbConn != nil {
		// TODO handle err, maybe not needed?
		var _ = TestdbConn.Close()
	}

	err := exec.Command("dropdb", "-h", pghost, "-U", pguser, "-p", pgportStr, testdb).Run()
	if err != nil {
		Fail(fmt.Sprintf("Could not drop db: %s,%v", testdb, err))

	}
}
