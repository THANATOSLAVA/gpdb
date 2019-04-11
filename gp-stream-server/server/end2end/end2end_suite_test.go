package end2end_test

import (
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/golang/protobuf/proto"
	"github.com/greenplum-db/gp-common-go-libs/gplog"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/common"
	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
	"github.com/pivotal/gp-stream-server/utils/db"
	"github.com/pivotal/gp-stream-server/utils/testhelper"
	"github.com/pkg/errors"
	"golang.org/x/net/context"
	"google.golang.org/grpc"
)

var gpssPath = "../../gpss"
var protobufFmtSql = "../../protobuf_fmt/protobuf.sql"
var pghost string
var pgport int
var pgportStr string
var pguser string
var testdb = "testdb"
var gpssClient api.GpssClient

func TestEnd2end(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "End2end Suite")
}

func connectGpss(request *api.OpenRequest) (*api.Session, error) {
	session, err := gpssClient.Connect(context.Background(), &api.ConnectRequest{
		Host:     pghost,
		Port:     int32(pgport),
		Username: pguser,
		DB:       testdb,
	})
	if err != nil {
		return nil, errors.Errorf("gpss client failed to Connect(): %v", err)
	}

	request.Session = session

	_, err = gpssClient.Open(context.Background(), request)
	if err != nil {
		return nil, errors.Errorf("gpss client failed to Open(): %v", err)
	}

	return session, nil
}

func disconnectGpss(session *api.Session) error {
	_, err := gpssClient.Close(context.Background(), &api.CloseRequest{
		Session: session,
	})
	if err != nil {
		return errors.Errorf("gpss client failed to Close(): %v", err)
	}

	_, err = gpssClient.Disconnect(context.Background(), session)
	if err != nil {
		errors.Errorf("gpss client failed to Disconnect(): %v", err)
	}
	return nil
}

func writeInt32Row(session *api.Session, data []int32) {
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
	gpssClient.Write(context.Background(), &api.WriteRequest{
		Session: session,
		Rows: []*api.RowData{
			&api.RowData{
				Data: rowdata,
			},
		},
	})
}
func writeInt32(session *api.Session, value int32) {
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
	gpssClient.Write(context.Background(), &api.WriteRequest{
		Session: session,
		Rows: []*api.RowData{
			&api.RowData{
				Data: data,
			},
		},
	})
}

func writeMultipleInt32(session *api.Session, value int32, count int) {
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
	gpssClient.Write(context.Background(), req)
}

var _ = Describe("gpss end to end integration tests", func() {
	var testdbConn db.GPDBConnection
	var gpssProcess *os.Process

	BeforeSuite(func() {
		var err error
		gplog.InitializeLogging("gpss_end2end", "./")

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

		exec.Command("dropdb", "-h", pghost, "-U", pguser, "-p", pgportStr, testdb).Run()
		if err = exec.Command("createdb", "-h", pghost, "-U", pguser, "-p", pgportStr, testdb).Run(); err != nil {
			Fail(fmt.Sprintf("Could not create testdb: %v", err))
		}

		cmd := exec.Command("psql", "-h", pghost, "-U", pguser, "-p", pgportStr, testdb, "-f", protobufFmtSql)
		output, _ := cmd.CombinedOutput()
		if strings.Contains(string(output), "ERROR") {
			Fail(fmt.Sprintf("Could not set protobuf: %v", output))
		}

		testdbConn, err = db.OpenDBConn(testdb, pguser, "", pghost, pgport)
		if err != nil {
			Fail(fmt.Sprintf("Could not connect to database testdb: %v", err))
		}

		testhelper.AssertQueryRuns(testdbConn.Connection(), `CREATE EXTENSION IF NOT EXISTS gpss;`)

		// Start gpss
		cmd = exec.Command(gpssPath)
		if err = cmd.Start(); err != nil {
			Fail(fmt.Sprintf("Could not run gpss: %v", err))
		}
		time.Sleep(time.Second)
		gpssProcess = cmd.Process

		// Start client
		config := common.GetConfig("")
		conn, err := grpc.Dial(config.GrpcAddress(), grpc.WithInsecure())
		if err != nil {
			Fail(fmt.Sprintf("Could not connect to gpss: %v", err))
		}
		gpssClient = api.NewGpssClient(conn)
	})

	AfterSuite(func() {
		if gpssProcess != nil {
			gpssProcess.Kill()
		}

		if testdbConn != nil {
			testdbConn.Close()
		}

		exec.Command("dropdb", "-h", pghost, "-U", pguser, "-p", pgportStr, testdb).Run()
	})
	Describe("MERGE tests", func() {
		BeforeEach(func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP TABLE IF EXISTS tbl_int2;")
		})
		It("Merge table twice, reuse ext and tmp table", func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_int2(c1 int, c2 int);")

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

			session, err := connectGpss(request)
			Expect(err).Should(BeNil())

			writeInt32Row(session, []int32{1, 11})
			writeInt32Row(session, []int32{2, 22})
			writeInt32Row(session, []int32{3, 33})
			err = disconnectGpss(session)
			Expect(err).Should(BeNil())

			session, err = connectGpss(request)
			Expect(err).Should(BeNil())

			writeInt32Row(session, []int32{1, 111})
			writeInt32Row(session, []int32{4, 4444})
			disconnectGpss(session)

			type queryResult struct {
				C1 int
				C2 int
			}
			s := make([]queryResult, 0)
			testdbConn.Connection().Select(&s, "SELECT c1,c2 FROM tbl_int2 ORDER BY c1")
			Expect(len(s)).To(Equal(4))

			Expect(s[0].C2).To(Equal(111))
			Expect(s[1].C2).To(Equal(22))
			Expect(s[2].C2).To(Equal(33))
			Expect(s[3].C2).To(Equal(4444))
		})
	})
	Describe("INSERT tests", func() {
		BeforeEach(func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP TABLE IF EXISTS tbl_int;")
			testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP TABLE IF EXISTS stats_table;")
		})

		It("Insert with truncate table", func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_int(c1 int);")
			testhelper.AssertQueryRuns(testdbConn.Connection(), "INSERT INTO tbl_int values(1)")

			request := &api.OpenRequest{
				SchemaName: "public",
				TableName:  "tbl_int",
				Option: &api.OpenRequest_InsertOption{
					InsertOption: &api.InsertOption{
						InsertColumns: []string{"c1"},
						TruncateTable: true,
					}},
			}
			session, err := connectGpss(request)
			Expect(err).Should(BeNil())

			value := int32(15432)
			writeInt32(session, value)

			err = disconnectGpss(session)
			Expect(err).Should(BeNil())

			result := make([]int, 0)
			testdbConn.Connection().Select(&result, "SELECT count(*) from tbl_int where c1=$1", value)
			Expect(result[0]).To(Equal(1))

			result = make([]int, 0)
			testdbConn.Connection().Select(&result, "SELECT count(*) from tbl_int where c1=1")
			Expect(result[0]).To(Equal(0))
		})

		It("preSQL and postSQL should be executed in one same transaction", func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_int(c1 int);")
			testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE stats_table(id int, c1 timestamp, c2 text);")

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
			session, err := connectGpss(request)
			Expect(err).Should(BeNil())

			value := int32(15432)
			writeInt32(session, value)

			err = disconnectGpss(session)
			Expect(err).Should(BeNil())

			result := make([]int, 0)
			testdbConn.Connection().Select(&result, "SELECT count(*) from tbl_int where c1=$1", value)
			Expect(result[0]).To(Equal(1))

			type queryResult struct {
				Xmin int
				C1   string
				C2   string
			}
			s := make([]queryResult, 0)
			testdbConn.Connection().Select(&s, "SELECT xmin, c1,c2 from stats_table where id=$1", preID)
			Expect(len(s)).To(Equal(2))
			Expect(s[0].C2).To(Equal(msg1))
			Expect(s[1].C2).To(Equal(msg2))
			Expect(s[0].Xmin).To(Equal(s[1].Xmin))

			s = make([]queryResult, 0)
			testdbConn.Connection().Select(&s, "SELECT xmin, c1,c2 from stats_table where id=$1", postID)
			Expect(len(s)).To(Equal(2))
			Expect(s[0].C2).To(Equal(msg1))
			Expect(s[1].C2).To(Equal(msg2))
			Expect(s[0].Xmin).To(Equal(s[1].Xmin))
		})

		It("Open will error out when the PreSQL failed", func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_int(c1 int);")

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
			session, err := connectGpss(request)
			Expect(strings.Contains(err.Error(), "gpss client failed to Open()"))
			Expect(session).Should(BeNil())
		})

		It("postSQL will not be executed if the load is failed", func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_int(c1 smallint);")
			testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE stats_table(id int, c1 timestamp, c2 text);")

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
			session, err := connectGpss(request)
			Expect(err).Should(BeNil())

			// c1 is small int, insert an overflowed value
			value := int32(10000000)
			writeInt32(session, value)

			err = disconnectGpss(session)
			Expect(err).ShouldNot(BeNil())

			result := make([]int, 0)
			testdbConn.Connection().Select(&result, "SELECT count(*) from tbl_int")
			Expect(len(result)).To(Equal(1))
			Expect(result[0]).To(Equal(0))

			result = make([]int, 0)
			testdbConn.Connection().Select(&result, "SELECT count(*) from stats_table where id=$1", preID)
			Expect(len(result)).To(Equal(1))
			Expect(result[0]).To(Equal(2))

			result = make([]int, 0)
			testdbConn.Connection().Select(&result, "SELECT count(*) from stats_table where id=$1", postID)
			Expect(len(result)).To(Equal(1))
			Expect(result[0]).To(Equal(0))
		})

		It("client should get error when postSQL failed ", func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_int(c1 int);")
			testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE stats_table(id int, c1 timestamp, c2 text);")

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
			session, err := connectGpss(request)
			Expect(err).Should(BeNil())

			value := int32(10000)
			writeInt32(session, value)

			err = disconnectGpss(session)
			Expect(err).ShouldNot(BeNil())
			Expect(strings.Contains(err.Error(), "gpss client failed to Close()")).To(BeTrue())

			result := make([]int, 0)
			testdbConn.Connection().Select(&result, "SELECT count(*) from tbl_int")
			Expect(len(result)).To(Equal(1))
			Expect(result[0]).To(Equal(1))

			result = make([]int, 0)
			testdbConn.Connection().Select(&result, "SELECT count(*) from stats_table where id=$1", preID)
			Expect(len(result)).To(Equal(1))
			Expect(result[0]).To(Equal(2))

			result = make([]int, 0)
			testdbConn.Connection().Select(&result, "SELECT count(*) from stats_table where id=$1", postID)
			Expect(len(result)).To(Equal(1))
			Expect(result[0]).To(Equal(0))
		})

		It("segment reject limit reached", func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_int(c1 smallint);")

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
			session, err := connectGpss(request)
			Expect(err).Should(BeNil())

			// c1 is small int, insert an overflowed value
			value := int32(10000000)
			writeMultipleInt32(session, value, 4)

			_, err = gpssClient.Close(context.Background(), &api.CloseRequest{
				Session:      session,
				MaxErrorRows: -1,
			})
			gpssClient.Disconnect(context.Background(), session)
			Expect(err).NotTo(BeNil())
			Expect(err.Error()).To(ContainSubstring("Error row: Smallint overflow, v = 10000000\nError row: Smallint overflow, v = 10000000"))

			result := make([]int, 0)
			testdbConn.Connection().Select(&result, "SELECT count(*) from tbl_int")
			Expect(len(result)).To(Equal(1))
			Expect(result[0]).To(Equal(0))
		})

		It("load succeed with all error rows", func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_int(c1 smallint);")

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
			session, err := connectGpss(request)
			Expect(err).Should(BeNil())

			// c1 is small int, insert an overflowed value
			value := int32(10000000)
			writeMultipleInt32(session, value, 10)
			writeInt32(session, int32(1))

			stat, err := gpssClient.Close(context.Background(), &api.CloseRequest{
				Session:      session,
				MaxErrorRows: -1,
			})
			gpssClient.Disconnect(context.Background(), session)
			Expect(err).To(BeNil())
			Expect(len(stat.ErrorRows)).To(Equal(10))
			Expect(stat.ErrorRows[0]).To(Equal("Smallint overflow, v = 10000000"))

			result := make([]int, 0)
			testdbConn.Connection().Select(&result, "SELECT count(*) from tbl_int")
			Expect(len(result)).To(Equal(1))
			Expect(result[0]).To(Equal(1))
		})

		It("load succeed with limited error rows", func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_int(c1 smallint);")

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
			session, err := connectGpss(request)
			Expect(err).Should(BeNil())

			// c1 is small int, insert an overflowed value
			value := int32(10000000)
			writeMultipleInt32(session, value, 10)
			writeInt32(session, int32(1))

			stat, err := gpssClient.Close(context.Background(), &api.CloseRequest{
				Session:      session,
				MaxErrorRows: 3,
			})
			gpssClient.Disconnect(context.Background(), session)
			Expect(err).To(BeNil())
			Expect(len(stat.ErrorRows)).To(Equal(3))
			Expect(stat.ErrorRows[0]).To(Equal("Smallint overflow, v = 10000000"))

			result := make([]int, 0)
			testdbConn.Connection().Select(&result, "SELECT count(*) from tbl_int")
			Expect(len(result)).To(Equal(1))
			Expect(result[0]).To(Equal(1))
		})
	})
})
