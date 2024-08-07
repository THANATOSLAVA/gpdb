package dataapiutil

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"time"

	gpss "github.com/pivotal/gp-stream-server"
	"google.golang.org/grpc/credentials/insecure"

	"github.com/pivotal/gp-stream-server/utils/util"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	_ "google.golang.org/grpc/health"
	"google.golang.org/grpc/keepalive"

	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
)

var (
	ProjectPath string
)

const (
	InsertOperation = "INSERT"
	UpdateOperation = "UPDATE"
	MergeOperation  = "MERGE"
	csvFormat       = "CSV"
	protobufFormart = "PROTOBUF"
	delimitedFormat = "DELIMITED"
	avroFormat      = "AVRO"
	jsonFormat      = "JSON"
	binaryFormat    = "BINARY"
	customFormat    = "CUSTOM"
)

var ServiceConfig = `{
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

type splitFileOption struct {
	FileChunkSize      int
	FilePath           string
	GRPCMaxRecvMsgSize int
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
	ShadowPasswd           bool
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

type WriteParam struct {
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
	SplitFileOption splitFileOption
}

type keepaliveParam struct {
	Time                string
	Timeout             string
	PermitWithoutStream bool
	kpTime              time.Duration
	kpTimeout           time.Duration
}

type Config struct {
	Command            string
	ListSchemaParam    listSchemaParam
	ListTableParam     listTableParam
	DescribeTableParam describeTableParam
	WriteParam         WriteParam
	Gpsshost           string
	Gpssport           int32
	Gpdb               dbopt
	CertPath           string
	KeepAlive          *keepaliveParam
	// if the session is idle for SessionTimeout seconds, it'll be cleaned and its db connection will be released.
	SessionTimeout int32
}

type Authentication struct {
	Username string
	Password string
}

func (a *Authentication) GetRequestMetadata(ctx context.Context, uri ...string) (map[string]string, error) {
	return map[string]string{"username": a.Username, "password": a.Password}, nil
}

func (a *Authentication) RequireTransportSecurity() bool {
	return false
}

func (c *Config) validate() error {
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

func GetConfig(file string) (*Config, error) {
	c := &Config{}
	content, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(content, c); err != nil {
		return nil, err
	}
	if err := c.validate(); err != nil {
		return nil, err
	}
	return c, nil
}

func NewClient(c *Config, auth *Authentication) (api.GpssClient, error) {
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
			gpss.Glogger.Error(fmt.Sprintf("could not load client TLS keys: %v", err.Error()))
		}
		certPool := x509.NewCertPool()
		ca, err := os.ReadFile(caF)
		if err != nil {
			gpss.Glogger.Error(fmt.Sprintf("could not read client ca file: %v", err.Error()))
		}
		if ok := certPool.AppendCertsFromPEM(ca); !ok {
			gpss.Glogger.Error("could not append client ca")
		}
		creds := credentials.NewTLS(&tls.Config{
			ServerName:   "gpss_s", //same as the "CN(common name)" field in crt file
			Certificates: []tls.Certificate{certificate},
			RootCAs:      certPool,
		})
		if auth != nil {
			conn, err = grpc.Dial(address, grpc.WithTransportCredentials(creds), grpc.WithKeepaliveParams(kacp), grpc.WithPerRPCCredentials(auth))
		} else {
			conn, err = grpc.Dial(address, grpc.WithTransportCredentials(creds), grpc.WithKeepaliveParams(kacp))
		}
		if err != nil {
			return nil, err
		}
	} else {
		var err error
		if c.KeepAlive != nil {
			if auth != nil {
				conn, err = grpc.Dial(address, grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithKeepaliveParams(kacp), grpc.WithPerRPCCredentials(auth))
			} else {
				conn, err = grpc.Dial(address, grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithKeepaliveParams(kacp))
			}
		} else {
			if auth != nil {
				conn, err = grpc.Dial(address, grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithDefaultServiceConfig(ServiceConfig), grpc.WithPerRPCCredentials(auth))
			} else {
				conn, err = grpc.Dial(address, grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithDefaultServiceConfig(ServiceConfig))
			}
		}
		if err != nil {
			return nil, err
		}
	}
	cli := api.NewGpssClient(conn)
	return cli, nil
}

func connectGpssWithCtx(ctx context.Context, c *Config, cli api.GpssClient) (*api.Session, error) {
	req := &api.ConnectRequest{
		Host:           c.Gpdb.Host,
		Port:           c.Gpdb.Port,
		Username:       c.Gpdb.Username,
		Password:       c.Gpdb.Password,
		DB:             c.Gpdb.Database,
		SessionTimeout: c.SessionTimeout,
	}

	return cli.Connect(ctx, req)
}

func ConnectGpss(c *Config, cli api.GpssClient) (*api.Session, error) {
	return connectGpssWithCtx(context.Background(), c, cli)
}

func Open(cli api.GpssClient, session *api.Session, param WriteParam, operation string) error {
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
				ShadowPasswd:           param.Format.AvroOption.ShadowPasswd,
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
	case InsertOperation:
		openRequest.Option = &api.OpenRequest_InsertOption{
			InsertOption: &api.InsertOption{
				InsertColumns:        param.InsertColumns,
				ErrorLimitCount:      int64(param.ErrLimitCount),
				ErrorLimitPercentage: int32(param.ErrLimitPercent),
			},
		}
	case UpdateOperation:
		openRequest.Option = &api.OpenRequest_UpdateOption{
			UpdateOption: &api.UpdateOption{
				MatchColumns:         param.MatchColumns,
				UpdateColumns:        param.UpdateColumns,
				Condition:            param.Condition,
				ErrorLimitCount:      int64(param.ErrLimitCount),
				ErrorLimitPercentage: int32(param.ErrLimitPercent),
			},
		}
	case MergeOperation:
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

func Close(cli api.GpssClient, session *api.Session) (*api.TransferStats, error) {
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

func Abort(cli api.GpssClient, session *api.Session) error {
	closeRequest := &api.CloseRequest{
		Session: session,
		Abort:   true,
	}
	_, err := cli.Close(context.Background(), closeRequest)
	return err
}

func Disconnect(cli api.GpssClient, session *api.Session) {
	_, _ = cli.Disconnect(context.Background(), session)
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
