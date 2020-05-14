package end2end_test

import (
	"context"
	"fmt"
	"math/rand"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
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
	"google.golang.org/grpc"
)

var gpssPath = "../../gpss"
var configFile = "config.json"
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
		return errors.Errorf("gpss client failed to Disconnect(): %v", err)
	}
	return nil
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
	_, _ = gpssClient.Write(context.Background(), req)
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

		_ = exec.Command("dropdb", "-h", pghost, "-U", pguser, "-p", pgportStr, testdb).Run()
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

		testhelper.AssertQueryRuns(testdbConn, `CREATE EXTENSION IF NOT EXISTS gpss;`)

		// Start gpss
		cmd = exec.Command(gpssPath, configFile)
		if err = cmd.Start(); err != nil {
			Fail(fmt.Sprintf("Could not run gpss: %v", err))
		}
		time.Sleep(time.Second)
		gpssProcess = cmd.Process

		// Start client
		config, err := common.GetConfig("")
		if err != nil {
			Fail(err.Error())
		}
		conn, err := grpc.Dial(config.GrpcAddress(), grpc.WithInsecure())
		if err != nil {
			Fail(fmt.Sprintf("Could not connect to gpss: %v", err))
		}
		gpssClient = api.NewGpssClient(conn)
	})

	AfterSuite(func() {
		if gpssProcess != nil {
			_ = gpssProcess.Kill()
		}

		if testdbConn != nil {
			// TODO handle err, maybe not needed?
			var _ = testdbConn.Close()
		}

		_ = exec.Command("dropdb", "-h", pghost, "-U", pguser, "-p", pgportStr, testdb).Run()
	})
	Describe("INSERT tests", func() {
		BeforeEach(func() {
			testhelper.AssertQueryRuns(testdbConn, "DROP TABLE IF EXISTS tbl_int;")
			testhelper.AssertQueryRuns(testdbConn, "DROP TABLE IF EXISTS stats_table;")
		})

		It("Multiple insert with random external table", func() {
			testhelper.AssertQueryRuns(testdbConn, "CREATE TABLE tbl_int(c1 int);")

			request := &api.OpenRequest{
				SchemaName: "public",
				TableName:  "tbl_int",
				Option: &api.OpenRequest_InsertOption{
					InsertOption: &api.InsertOption{
						InsertColumns: []string{"c1"},
					}},
			}
			session1, err := connectGpss(request)
			Expect(err).Should(BeNil())
			session2, err := connectGpss(request)
			Expect(err).Should(BeNil())

			count := 0
			sql := `SELECT count(*) FROM
		pg_class c, pg_exttable e, pg_namespace n
		WHERE c.oid = e.reloid
		AND c.relnamespace = n.oid
		AND n.nspname = 'public'`
			err = testdbConn.Get(&count, sql)
			Expect(err).To(BeNil())
			Expect(count).To(Equal(2))

			g := sync.WaitGroup{}

			g.Add(2)
			go func() {
				for i := 0; i < 100; i++ {
					writeMultipleInt32(session1, rand.Int31(), 100)
				}
				g.Done()
			}()

			go func() {
				for i := 0; i < 100; i++ {
					writeMultipleInt32(session2, rand.Int31(), 100)
				}
				g.Done()
			}()
			g.Wait()
			err = disconnectGpss(session1)
			Expect(err).Should(BeNil())

			err = disconnectGpss(session2)
			Expect(err).Should(BeNil())

			result := make([]int, 0)
			err = testdbConn.Select(&result, "SELECT count(*) from tbl_int")
			Expect(err).Should(BeNil())
			Expect(result[0]).To(Equal(2 * 100 * 100))
		})
	})
})
