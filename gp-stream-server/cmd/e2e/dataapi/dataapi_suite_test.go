package dataapi_test

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	gpss "github.com/pivotal/gp-stream-server"
	"io/ioutil"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/golang/protobuf/proto"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/cmd/e2e/testutil"
	"github.com/pivotal/gp-stream-server/common"
	"github.com/pivotal/gp-stream-server/utils/db"
	"github.com/pivotal/gp-stream-server/utils/util"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	_ "google.golang.org/grpc/health"
	"google.golang.org/grpc/keepalive"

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
	endAll()
})

var _ = BeforeEach(func() {
	fmt.Println(time.Now(), "Test started:", CurrentGinkgoTestDescription().TestText)
})

var _ = AfterEach(func() {
	fmt.Println(time.Now(), "Test finished:", CurrentGinkgoTestDescription().TestText)
})

const (
	insertOperation = "INSERT"
	updateOperation = "UPDATE"
	mergeOperation  = "MERGE"
	csvFormat       = "CSV"
	protobufFormart = "PROTOBUF"
	delimitedFormat = "DELIMITED"
	avroFormat      = "AVRO"
	jsonFormat      = "JSON"
	binaryFormat    = "BINARY"
	customFormat    = "CUSTOM"
)

var serviceConfig = `{
	"loadBalancingPolicy": "round_robin",
	"healthCheckConfig": {
		"serviceName": ""
	}
}`

type dbopt struct {
	Host     string
	Port     int32
	Username string
	Password string
	Database string
}

type listSchemaParam struct {
}

type listTableParam struct {
	Schema string
}

type describeTableParam struct {
	Schema string
	Table  string
}

type columnInfo struct {
	Name string
	Type string
}

type tableData struct {
	Count      int
	Columns    []columnInfo
	Size       map[string]int
	InsertFile string
	UpdateFile string
	ResultFile string
}

type format struct {
	FormatType      string
	CsvOption       csvOption
	DelimitedOption delimitedOption
	AvroOption      avroOption
	JsonOption      jsonOption
	BinaryOption    binaryOption
	CustomOption    customOption
}

type csvOption struct {
	Columns           []*api.IntermediateColumn
	Delimiter         string
	Quote             string
	Null              string
	Escape            string
	ForceNotNull      string
	Newline           string
	FillMissingFields bool
	Header            bool
}

type delimitedOption struct {
	Columns   []*api.IntermediateColumn
	Delimiter string
}

type avroOption struct {
	SourceColumnName       string
	SchemaURL              string
	SchemaPathOnGpdb       string
	SchemaCaOnGpdb         string
	SchemaCertOnGpdb       string
	SchemaKeyOnGpdb        string
	SchemaMinTlsVersion    string
	BytesToBase64          bool
	IgnoreDeserializeError bool
}

type jsonOption struct {
	Columns *api.IntermediateColumn
}

type binaryOption struct {
	SourceColumnName string
}

type customOption struct {
	Columns []*api.IntermediateColumn
	Name    string
	Options []string
}

type writeParam struct {
	Schema          string
	StagingSchema   string
	Table           string
	TableData       tableData
	InsertColumns   []string
	MatchColumns    []string
	UpdateColumns   []string
	Condition       string
	ErrLimitCount   int32
	ErrLimitPercent int32
	Format          format
}

type keepaliveParam struct {
	Time                string
	Timeout             string
	PermitWithoutStream bool
	kpTime              time.Duration
	kpTimeout           time.Duration
}

type config struct {
	Command            string
	ListSchemaParam    listSchemaParam
	ListTableParam     listTableParam
	DescribeTableParam describeTableParam
	WriteParam         writeParam
	Gpsshost           string
	Gpssport           int32
	Gpdb               dbopt
	CertPath           string
	KeepAlive          *keepaliveParam
}

func (c *config) validate() error {
	if c.KeepAlive != nil {
		d := util.NewDuration(c.KeepAlive.Time)
		err := d.ValidateAndParse()
		if err != nil {
			return err
		}
		c.KeepAlive.kpTime = d.GetDurationTime()
		d = util.NewDuration(c.KeepAlive.Timeout)
		err = d.ValidateAndParse()
		if err != nil {
			return err
		}
		c.KeepAlive.kpTimeout = d.GetDurationTime()
	}
	return nil
}

func getConfig(file string) *config {
	c := &config{}
	content, err := ioutil.ReadFile(file)
	if err != nil {
		Fail(err.Error())
	}
	if err := json.Unmarshal(content, c); err != nil {
		Fail(err.Error())
	}
	if err := c.validate(); err != nil {
		Fail(err.Error())
	}
	return c
}

func newClient(c *config) api.GpssClient {
	address := fmt.Sprintf("%s:%d", c.Gpsshost, c.Gpssport)
	var conn *grpc.ClientConn

	var kacp = keepalive.ClientParameters{}
	if c.KeepAlive != nil {
		kacp.Time = c.KeepAlive.kpTime
		kacp.Timeout = c.KeepAlive.kpTimeout
		kacp.PermitWithoutStream = c.KeepAlive.PermitWithoutStream
	}

	if c.CertPath != "" {
		ccrt := path.Join(c.CertPath, "client.crt")
		ckey := path.Join(c.CertPath, "client.key")
		caF := path.Join(c.CertPath, "ca.crt")
		certificate, err := tls.LoadX509KeyPair(ccrt, ckey)
		if err != nil {
			Fail(fmt.Sprintf("could not load client TLS keys: %v", err.Error()))
		}
		certPool := x509.NewCertPool()
		ca, err := ioutil.ReadFile(caF)
		if err != nil {
			Fail(fmt.Sprintf("could not read client ca file: %v", err.Error()))
		}
		if ok := certPool.AppendCertsFromPEM(ca); !ok {
			Fail("could not append client ca")
		}
		creds := credentials.NewTLS(&tls.Config{
			ServerName:   "gpss_s", //same as the "CN(common name)" field in crt file
			Certificates: []tls.Certificate{certificate},
			RootCAs:      certPool,
		})
		conn, err = grpc.Dial(address, grpc.WithTransportCredentials(creds), grpc.WithKeepaliveParams(kacp))
		if err != nil {
			Fail(err.Error())
		}
	} else {
		var err error
		if c.KeepAlive != nil {
			conn, err = grpc.Dial(address, grpc.WithInsecure(), grpc.WithKeepaliveParams(kacp))
		} else {
			conn, err = grpc.Dial(address, grpc.WithInsecure(), grpc.WithDefaultServiceConfig(serviceConfig))
		}
		if err != nil {
			Fail(err.Error())
		}
	}
	cli := api.NewGpssClient(conn)
	return cli
}

func connectGpssWithCtx(ctx context.Context, c *config, cli api.GpssClient) (*api.Session, error) {
	req := &api.ConnectRequest{
		Host:     c.Gpdb.Host,
		Port:     c.Gpdb.Port,
		Username: c.Gpdb.Username,
		Password: c.Gpdb.Password,
		DB:       c.Gpdb.Database,
	}

	return cli.Connect(ctx, req)
}

func connectGpss(c *config, cli api.GpssClient) (*api.Session, error) {
	return connectGpssWithCtx(context.Background(), c, cli)
}

func open(cli api.GpssClient, session *api.Session, param writeParam, operation string) error {
	openRequest := &api.OpenRequest{
		Session:       session,
		SchemaName:    param.Schema,
		StagingSchema: param.StagingSchema,
		TableName:     param.Table,
	}
	switch param.Format.FormatType {
	case protobufFormart:
		openRequest.Format = &api.OpenRequest_Proto{
			Proto: "PROTOBUF",
		}
	case csvFormat:
		openRequest.Format = &api.OpenRequest_Csv{
			Csv: &api.FormatCSV{
				Columns:           param.Format.CsvOption.Columns,
				Delimiter:         param.Format.CsvOption.Delimiter,
				Quote:             param.Format.CsvOption.Quote,
				Null:              param.Format.CsvOption.Null,
				Escape:            param.Format.CsvOption.Escape,
				ForceNotNull:      param.Format.CsvOption.ForceNotNull,
				Header:            param.Format.CsvOption.Header,
				Newline:           param.Format.CsvOption.Newline,
				FillMissingFields: param.Format.CsvOption.FillMissingFields,
			},
		}
	case delimitedFormat:
		openRequest.Format = &api.OpenRequest_Delimited{
			Delimited: &api.FormatDelimited{
				Columns:   param.Format.DelimitedOption.Columns,
				Delimiter: param.Format.DelimitedOption.Delimiter,
			},
		}
	case avroFormat:
		openRequest.Format = &api.OpenRequest_Avro{
			Avro: &api.FormatAvro{
				SourceColumnName:       param.Format.AvroOption.SourceColumnName,
				SchemaUrl:              param.Format.AvroOption.SchemaURL,
				BytesToBase64:          param.Format.AvroOption.BytesToBase64,
				IgnoreDeserializeError: param.Format.AvroOption.IgnoreDeserializeError,
				SchemaPathOnGpdb:       getSchemaPath(param.Format.AvroOption.SchemaPathOnGpdb),
				SchemaCaOnGpdb:         param.Format.AvroOption.SchemaCaOnGpdb,
				SchemaCertOnGpdb:       param.Format.AvroOption.SchemaCertOnGpdb,
				SchemaKeyOnGpdb:        param.Format.AvroOption.SchemaKeyOnGpdb,
				SchemaMinTlsVersion:    param.Format.AvroOption.SchemaMinTlsVersion,
			},
		}
	case jsonFormat:
		openRequest.Format = &api.OpenRequest_Json{
			Json: &api.FormatJSON{
				Column: param.Format.JsonOption.Columns,
			},
		}
	case binaryFormat:
		openRequest.Format = &api.OpenRequest_Binary{
			Binary: &api.FormatBinary{
				SourceColumnName: param.Format.BinaryOption.SourceColumnName,
			},
		}
	case customFormat:
		openRequest.Format = &api.OpenRequest_Custom{
			Custom: &api.FormatCustom{
				Columns: param.Format.CustomOption.Columns,
				Name:    param.Format.CustomOption.Name,
				Options: param.Format.CustomOption.Options,
			},
		}

	default:
		openRequest.Format = &api.OpenRequest_Proto{
			Proto: "PROTOBUF",
		}

	}
	switch operation {
	case insertOperation:
		openRequest.Option = &api.OpenRequest_InsertOption{
			InsertOption: &api.InsertOption{
				InsertColumns:        param.InsertColumns,
				ErrorLimitCount:      int64(param.ErrLimitCount),
				ErrorLimitPercentage: int32(param.ErrLimitPercent),
			},
		}
	case updateOperation:
		openRequest.Option = &api.OpenRequest_UpdateOption{
			UpdateOption: &api.UpdateOption{
				MatchColumns:         param.MatchColumns,
				UpdateColumns:        param.UpdateColumns,
				Condition:            param.Condition,
				ErrorLimitCount:      int64(param.ErrLimitCount),
				ErrorLimitPercentage: int32(param.ErrLimitPercent),
			},
		}
	case mergeOperation:
		openRequest.Option = &api.OpenRequest_MergeOption{
			MergeOption: &api.MergeOption{
				InsertColumns:        param.InsertColumns,
				MatchColumns:         param.MatchColumns,
				UpdateColumns:        param.UpdateColumns,
				Condition:            param.Condition,
				ErrorLimitCount:      int64(param.ErrLimitCount),
				ErrorLimitPercentage: int32(param.ErrLimitPercent),
			},
		}
	default:
		return errors.New("Invalid operation:" + operation)
	}
	_, err := cli.Open(context.Background(), openRequest)
	return err
}

func prepareProtobufData(param writeParam) ([]*api.RowData, error) {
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

func writeDataForProtobuf(cli api.GpssClient, session *api.Session, param writeParam, operation string) (err error) {
	//prepare data
	var data []*api.RowData
	if param.TableData.InsertFile == "" && param.TableData.UpdateFile == "" {
		data, err = prepareProtobufData(param)
		if err != nil {
			return
		}
	} else {
		switch operation {
		case insertOperation:
			data, err = prepareProtobufDataByFile(param.TableData.InsertFile)
		case updateOperation:
			data, err = prepareProtobufDataByFile(param.TableData.UpdateFile)
		case mergeOperation:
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

func cliExec(cli api.GpssClient, session *api.Session, param writeParam, operation string) (*api.TransferStats, error) {
	err := open(cli, session, param, operation)
	if err != nil {
		return nil, err
	}

	err = writeDataForProtobuf(cli, session, param, operation)
	if err != nil {
		return nil, err
	}
	return close(cli, session)
}

func close(cli api.GpssClient, session *api.Session) (*api.TransferStats, error) {
	var closeRequest *api.CloseRequest
	if session != nil {
		closeRequest = &api.CloseRequest{
			Session: session,
		}
	} else {
		closeRequest = &api.CloseRequest{}
	}
	return cli.Close(context.Background(), closeRequest)
}

func abort(cli api.GpssClient, session *api.Session) error {
	closeRequest := &api.CloseRequest{
		Session: session,
		Abort:   true,
	}
	_, err := cli.Close(context.Background(), closeRequest)
	return err
}

func disconnect(cli api.GpssClient, session *api.Session) {
	_, _ = cli.Disconnect(context.Background(), session)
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

func (clis *cliList) doParallelInsert(cli *client, c *config) {
	err := open(cli.gpssClient, cli.session, c.WriteParam, insertOperation)
	if err != nil {
		fmt.Println(err.Error())
		Fail(err.Error())
	}
	clis.errc <- writeDataForProtobuf(cli.gpssClient, cli.session, c.WriteParam, insertOperation)
}

func (clis *cliList) parallelInsert(c *config) error {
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
		_, err := close(cli.gpssClient, cli.session)
		if err != nil {
			return err
		}
	}
	return nil
}

func getSchemaPath(configFile string) string {
	if configFile == "" {
		return configFile
	}
	schemaPath := path.Join(ProjectPath, "dataapi/file", configFile)
	schemaPath, err := filepath.Abs(schemaPath)
	if err != nil {
		gpss.Glogger.Error("Get schema path failed: %s .", err)
		return ""
	}
	return schemaPath
}
