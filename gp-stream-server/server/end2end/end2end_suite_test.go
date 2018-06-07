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
	"github.com/greenplum-db/gp-common-go-libs/testhelper"
	"github.com/greenplum-db/gpss/server"
	api "github.com/greenplum-db/gpss/server/api/proto/go"
	"github.com/greenplum-db/gpss/utils/db"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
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

func connectGpss(schema string, table string) *api.Session {
	session, err := gpssClient.Connect(context.Background(), &api.ConnectRequest{
		Host:     pghost,
		Port:     int32(pgport),
		Username: pguser,
		DB:       testdb,
	})
	if err != nil {
		Fail(fmt.Sprintf("gpss client failed to Connect(): %v", err))
	}

	_, err = gpssClient.Open(context.Background(), &api.OpenRequest{
		Session:    session,
		SchemaName: schema,
		TableName:  table,
		Option: &api.OpenRequest_InsertOption{
			InsertOption: &api.InsertOption{
				InsertColumns: []string{"c1"},
				TruncateTable: true,
			}},
	})
	if err != nil {
		Fail(fmt.Sprintf("gpss client failed to Open(): %v", err))
	}

	return session
}

func disconnectGpss(session *api.Session) {
	_, err := gpssClient.Close(context.Background(), &api.CloseRequest{
		Session: session,
	})
	if err != nil {
		Fail(fmt.Sprintf("gpss client failed to Close(): %v", err))
	}

	_, err = gpssClient.Disconnect(context.Background(), session)
	if err != nil {
		Fail(fmt.Sprintf("gpss client failed to Disconnect(): %v", err))
	}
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

		testdbConn, err = db.OpenDBConn(testdb, pguser, pghost, pgport)
		if err != nil {
			Fail(fmt.Sprintf("Could not connect to database testdb: %v", err))
		}

		// Start gpss
		cmd = exec.Command(gpssPath)
		if err = cmd.Start(); err != nil {
			Fail(fmt.Sprintf("Could not run gpss: %v", err))
		}
		time.Sleep(time.Second)
		gpssProcess = cmd.Process

		// Start client
		config := server.GetConfig("")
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

	Describe("INSERT tests", func() {
		BeforeEach(func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP TABLE IF EXISTS tbl_int;")
		})

		It("Insert with truncate table", func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_int(c1 int);")
			testhelper.AssertQueryRuns(testdbConn.Connection(), "INSERT INTO tbl_int values(1)")

			value := int32(15432)
			session := connectGpss("public", "tbl_int")
			writeInt32(session, value)
			disconnectGpss(session)

			result := make([]int, 0)
			testdbConn.Connection().Select(&result, fmt.Sprintf("SELECT count(*) from tbl_int where c1=%d", value))
			Expect(result[0]).To(Equal(1))

			result = make([]int, 0)
			testdbConn.Connection().Select(&result, "SELECT count(*) from tbl_int where c1=1")
			Expect(result[0]).To(Equal(0))
		})
	})
})
