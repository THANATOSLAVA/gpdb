package dataapi_test

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	//nolint:staticcheck
	"github.com/golang/protobuf/proto"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/cmd/e2e/testutil"
	"github.com/pivotal/gp-stream-server/common"
	dataapiutil "github.com/pivotal/gp-stream-server/utils/dataapi"
	"github.com/pivotal/gp-stream-server/utils/db"

	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
)

var (
	totalCtx, endAll = context.WithTimeout(context.Background(), 30*time.Minute)
	gpsscmd          *exec.Cmd
	sconfig          *common.Config
	testdb           db.GPDBConnection
	gpssSrc          string
	ProjectPath      string
)

func TestFileload(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "DataAPI Suite")
}

var _ = BeforeSuite(func() {
	var ok bool
	ProjectPath = "../"
	gpssSrc, ok = os.LookupEnv("GPSS_SRC_PATH")
	if !ok {
		Fail("GPSS_SRC_PATH is not set")
	}
	testdb = testutil.OpenTestDbConnection()
	var err error
	sconfig, err = common.GetConfig("")
	if err != nil {
		Fail(err.Error())
	}
	gpsscmd, err = testutil.StartGpssServerWithConfigNoOutput(totalCtx, sconfig)
	Expect(err).To(BeNil())
})

var _ = AfterSuite(func() {
	testutil.ShutdownGpssAndSaveCoverageProfile(gpsscmd)
	testdb.Close()
	endAll()
})

var _ = BeforeEach(func() {
	fmt.Println(time.Now(), "Test started:", CurrentGinkgoTestDescription().TestText)
})

var _ = AfterEach(func() {
	fmt.Println(time.Now(), "Test finished:", CurrentGinkgoTestDescription().TestText)
})

func prepareProtobufData(param dataapiutil.WriteParam) ([]*api.RowData, error) {
	var data []*api.RowData

	for i := 0; i < param.TableData.Count; i++ {
		row := &api.Row{}
		for _, col := range param.TableData.Columns {
			column := &api.DBValue{}
			switch col.Type {
			case "int":
				column.DBType = &api.DBValue_Int32Value{Int32Value: 1}
			case "string":
				column.DBType = &api.DBValue_StringValue{StringValue: "abc"}
			case "bit":
				column.DBType = &api.DBValue_StringValue{StringValue: "1010101010"}
			case "null":
				column.DBType = &api.DBValue_NullValue{}
			}
			row.Columns = append(row.Columns, column)
		}

		rawdata, _ := proto.Marshal(row)
		data = append(data, &api.RowData{Data: rawdata})
	}
	return data, nil
}

func prepareProtobufDataByFile(file string) ([]*api.RowData, error) {
	var data []*api.RowData

	if file == "" {
		return nil, errors.New("invalid data file")
	}

	f, err := os.Open(fmt.Sprintf("file/%s", file))
	if err != nil {
		return nil, err
	}

	defer f.Close()
	rd := bufio.NewReader(f)
	for {
		var num int32
		row := &api.Row{}
		line, err := rd.ReadString('\n')
		if err != nil {
			break
		}
		line = strings.TrimRight(line, "\n")
		tokens := strings.Split(line, ",")
		for _, token := range tokens {
			column := &api.DBValue{}
			_, err = fmt.Sscanf(token, "%d", &num)
			if err != nil {
				if token == "NULL" {
					column.DBType = &api.DBValue_NullValue{}
				} else {
					column.DBType = &api.DBValue_StringValue{StringValue: token}
				}
			} else {
				column.DBType = &api.DBValue_Int32Value{Int32Value: num}
			}
			row.Columns = append(row.Columns, column)
		}
		rawdata, _ := proto.Marshal(row)
		data = append(data, &api.RowData{Data: rawdata})
	}
	return data, nil
}

func writeDataForProtobuf(cli api.GpssClient, session *api.Session, param dataapiutil.WriteParam, operation string) (err error) {
	//prepare data
	var data []*api.RowData
	if param.TableData.InsertFile == "" && param.TableData.UpdateFile == "" {
		data, err = prepareProtobufData(param)
		if err != nil {
			return
		}
	} else {
		switch operation {
		case dataapiutil.InsertOperation:
			data, err = prepareProtobufDataByFile(param.TableData.InsertFile)
		case dataapiutil.UpdateOperation:
			data, err = prepareProtobufDataByFile(param.TableData.UpdateFile)
		case dataapiutil.MergeOperation:
			data, err = prepareProtobufDataByFile(param.TableData.UpdateFile)
		}
		if err != nil {
			return
		}
	}
	_, err = cli.Write(context.Background(),
		&api.WriteRequest{
			Session: session,
			Rows:    data,
		})
	return
}

func cliExec(cli api.GpssClient, session *api.Session, param dataapiutil.WriteParam, operation string) (*api.TransferStats, error) {
	err := dataapiutil.Open(cli, session, param, operation)
	if err != nil {
		return nil, err
	}

	err = writeDataForProtobuf(cli, session, param, operation)
	if err != nil {
		return nil, err
	}
	return dataapiutil.Close(cli, session)
}

type client struct {
	gpssClient api.GpssClient
	session    *api.Session
}

type cliList struct {
	clients []*client
	errc    chan error
}

func newCliList() *cliList {
	return &cliList{
		clients: make([]*client, 0),
		errc:    make(chan error),
	}
}

func (clis *cliList) doParallelInsert(cli *client, c *dataapiutil.Config) {
	err := dataapiutil.Open(cli.gpssClient, cli.session, c.WriteParam, dataapiutil.InsertOperation)
	if err != nil {
		fmt.Println(err.Error())
		Fail(err.Error())
	}
	clis.errc <- writeDataForProtobuf(cli.gpssClient, cli.session, c.WriteParam, dataapiutil.InsertOperation)
}

func (clis *cliList) parallelInsert(c *dataapiutil.Config) error {
	nclis := len(clis.clients)
	if nclis == 0 {
		return errors.New("empty client list")
	}
	// do insert without close
	for _, cli := range clis.clients {
		go clis.doParallelInsert(cli, c)
	}
	// wait for insert done
	for nclis > 0 {
		err := <-clis.errc
		if err != nil {
			return err
		}
		nclis--
	}
	// close clients
	for _, cli := range clis.clients {
		_, err := dataapiutil.Close(cli.gpssClient, cli.session)
		if err != nil {
			return err
		}
	}
	return nil
}
