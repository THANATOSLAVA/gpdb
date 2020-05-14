package end2end

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/golang/protobuf/proto"
	"github.com/greenplum-db/gp-common-go-libs/gplog"
	. "github.com/onsi/ginkgo"
	"github.com/pivotal/gp-stream-server/common"
	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
	"github.com/pivotal/gp-stream-server/utils/db"
	"github.com/pivotal/gp-stream-server/utils/testhelper"
	"github.com/pkg/errors"
	"google.golang.org/grpc"

	google_protobuf "github.com/golang/protobuf/ptypes/timestamp"
)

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
			&api.RowData{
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
			&api.RowData{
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

	_ = exec.Command("dropdb", "-h", pghost, "-U", pguser, "-p", pgportStr, "--if-exist", testdb).Run()
	if err = exec.Command("createdb", "-h", pghost, "-U", pguser, "-p", pgportStr, testdb).Run(); err != nil {
		Fail(fmt.Sprintf("Could not create testdb: %v", err))
	}

	cmd := exec.Command("psql", "-h", pghost, "-U", pguser, "-p", pgportStr, testdb, "-f", protobufFmtSql)
	output, _ := cmd.CombinedOutput()
	if strings.Contains(string(output), "ERROR") {
		Fail(fmt.Sprintf("Could not set protobuf: %v", output))
	}

	TestdbConn, err = db.OpenDBConn(testdb, pguser, "", pghost, pgport)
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
	conn, err := grpc.Dial(config.GrpcAddress(), grpc.WithInsecure())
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
