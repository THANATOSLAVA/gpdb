package main

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io/ioutil"
	"log"
	"os"
	"path"
	"strings"

	_ "google.golang.org/grpc/health"

	"github.com/golang/protobuf/proto"
	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
	"google.golang.org/grpc"

	"google.golang.org/grpc/credentials"
)

const (
	insertOperation = "INSERT"
	updateOperation = "UPDATE"
	mergeOperation  = "MERGE"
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
	Count   int
	Columns []columnInfo
	Size    map[string]int
	File    string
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
}

func (c *config) validate() bool {
	return true
}

func getConfig(file string) (*config, error) {
	c := &config{}
	content, err := ioutil.ReadFile(file)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(content, c); err != nil {
		return nil, err
	}
	if !c.validate() {
		return nil, fmt.Errorf("invalid config")
	}
	return c, nil
}

type client struct {
	gpssClient api.GpssClient
	session    *api.Session
}

func connectGpss(c *config) (*client, error) {
	address := fmt.Sprintf("%s:%d", c.Gpsshost, c.Gpssport)

	var conn *grpc.ClientConn
	if c.CertPath != "" {
		ccrt := path.Join(c.CertPath, "client.crt")
		ckey := path.Join(c.CertPath, "client.key")
		caF := path.Join(c.CertPath, "ca.crt")
		certificate, err := tls.LoadX509KeyPair(ccrt, ckey)
		if err != nil {
			log.Fatalf("could not load client TLS keys: %v", err.Error())
		}
		certPool := x509.NewCertPool()
		ca, err := ioutil.ReadFile(caF)
		if err != nil {
			log.Fatalf("could not read client ca file: %v", err.Error())
		}
		if ok := certPool.AppendCertsFromPEM(ca); !ok {
			log.Fatalf("could not append client ca")
		}
		creds := credentials.NewTLS(&tls.Config{
			ServerName:   "gpss_s", //same as the "CN(common name)" field in crt file
			Certificates: []tls.Certificate{certificate},
			RootCAs:      certPool,
		})
		conn, err = grpc.Dial(address, grpc.WithTransportCredentials(creds))
		if err != nil {
			return nil, err
		}
	} else {
		var err error
		conn, err = grpc.Dial(address, grpc.WithInsecure(), grpc.WithDefaultServiceConfig(serviceConfig))
		if err != nil {
			return nil, err
		}
	}
	cli := api.NewGpssClient(conn)
	req := &api.ConnectRequest{
		Host:     c.Gpdb.Host,
		Port:     c.Gpdb.Port,
		Username: c.Gpdb.Username,
		Password: c.Gpdb.Password,
		DB:       c.Gpdb.Database,
	}

	session, err := cli.Connect(context.Background(), req)
	return &client{gpssClient: cli, session: session}, err
}

func listSchema(cli *client, _ listSchemaParam, hasSession bool) error {
	var err error
	var schemas *api.Schemas
	if hasSession {
		schemas, err = cli.gpssClient.ListSchema(context.Background(),
			&api.ListSchemaRequest{Session: cli.session})
	} else {
		schemas, err = cli.gpssClient.ListSchema(context.Background(),
			&api.ListSchemaRequest{})
	}
	if err == nil {
		for _, schema := range schemas.Schemas {
			fmt.Println(schema)
		}
	}

	return err
}

func listTable(cli *client, param listTableParam, hasSession bool) error {
	var err error
	var tables *api.Tables
	if hasSession {
		tables, err = cli.gpssClient.ListTable(context.Background(),
			&api.ListTableRequest{Session: cli.session, Schema: param.Schema})
	} else {
		tables, err = cli.gpssClient.ListTable(context.Background(),
			&api.ListTableRequest{})
	}
	if err == nil {
		for _, table := range tables.Tables {
			fmt.Println(table)
		}
	}

	return err
}

func describeTable(cli *client, param describeTableParam, hasSession bool) error {
	var err error
	var columns *api.Columns
	if hasSession {
		columns, err = cli.gpssClient.DescribeTable(context.Background(),
			&api.DescribeTableRequest{Session: cli.session, SchemaName: param.Schema, TableName: param.Table})
	} else {
		columns, err = cli.gpssClient.DescribeTable(context.Background(),
			&api.DescribeTableRequest{})
	}
	if err == nil {
		for _, column := range columns.Columns {
			fmt.Println(column)
		}

	}

	return err
}

func openNoSession(cli *client) error {
	openRequest := &api.OpenRequest{
		SchemaName: "schema",
		TableName:  "table",
		Option: &api.OpenRequest_InsertOption{
			InsertOption: &api.InsertOption{
				InsertColumns: []string{"a"},
			},
		},
	}
	_, err := cli.gpssClient.Open(context.Background(), openRequest)
	return err
}

func openNoOption(cli *client) error {
	openRequest := &api.OpenRequest{
		Session: cli.session,
	}
	_, err := cli.gpssClient.Open(context.Background(), openRequest)
	return err
}

func open(cli *client, param writeParam, operation string) error {
	openRequest := &api.OpenRequest{
		Session:       cli.session,
		SchemaName:    param.Schema,
		StagingSchema: param.StagingSchema,
		TableName:     param.Table,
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
	_, err := cli.gpssClient.Open(context.Background(), openRequest)
	return err
}

func close(cli *client, hasSession bool) error {
	var closeRequest *api.CloseRequest
	if hasSession {
		closeRequest = &api.CloseRequest{
			Session: cli.session,
		}
	} else {
		closeRequest = &api.CloseRequest{}
	}
	transStatus, err := cli.gpssClient.Close(context.Background(), closeRequest)
	if err == nil {
		fmt.Println(transStatus)
	}
	return err
}

func abort(cli *client) error {
	closeRequest := &api.CloseRequest{
		Session: cli.session,
		Abort:   true,
	}
	_, err := cli.gpssClient.Close(context.Background(), closeRequest)
	return err
}

func disconnect(cli *client) {
	_, _ = cli.gpssClient.Disconnect(context.Background(), cli.session)
}

func prepareData(param writeParam) ([]*api.RowData, error) {
	var data []*api.RowData

	if param.TableData.File != "" {
		f, err := os.Open(fmt.Sprintf("file/%s", param.TableData.File))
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
	} else {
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
	}
	return data, nil
}

func doInsert(cli *client, param writeParam, hasSession bool, hasRows bool) error {
	//prepare data
	data, err := prepareData(param)
	if err != nil {
		return err
	}

	//write
	if hasSession {
		if hasRows {
			_, err = cli.gpssClient.Write(context.Background(),
				&api.WriteRequest{
					Session: cli.session,
					Rows:    data,
				})
		} else {
			_, err = cli.gpssClient.Write(context.Background(),
				&api.WriteRequest{
					Session: cli.session,
				})
		}
	} else {
		_, err = cli.gpssClient.Write(context.Background(),
			&api.WriteRequest{})
	}

	return err
}

func insert(cli *client, param writeParam, hasSession bool, hasRows bool) error {
	//open
	err := open(cli, param, insertOperation)
	if err != nil {
		return err
	}
	err = doInsert(cli, param, hasSession, hasRows)
	if err != nil {
		return err
	}
	return close(cli, true)
}

func insertWithoutClose(cli *client, param writeParam, hasSession bool, hasRows bool) error {
	//open
	err := open(cli, param, insertOperation)
	if err != nil {
		return err
	}
	return doInsert(cli, param, hasSession, hasRows)
}

func writeData(cli *client, param writeParam) error {
	//prepare data
	data, err := prepareData(param)
	if err != nil {
		return err
	}

	_, err = cli.gpssClient.Write(context.Background(),
		&api.WriteRequest{
			Session: cli.session,
			Rows:    data,
		})

	return err
}

func update(cli *client, param writeParam) error {
	var err error
	//open
	err = open(cli, param, updateOperation)
	if err != nil {
		return err
	}
	//write
	err = writeData(cli, param)
	if err != nil {
		return err
	}

	//close
	err = close(cli, true)
	fmt.Println(err)

	return err
}

func merge(cli *client, param writeParam) error {
	var err error
	//open
	err = open(cli, param, mergeOperation)
	if err != nil {
		return err
	}
	//write
	err = writeData(cli, param)
	if err != nil {
		return err
	}
	//close
	err = close(cli, true)

	return err
}

type cliList struct {
	clients []*client
	errc	chan error
}

func newCliList() *cliList {
	return &cliList{
		clients: make([]*client, 0),
		errc: make(chan error),
	}
}

func (clis *cliList) doParallelInsert(cli *client, c *config) {
	clis.errc <- insertWithoutClose(cli, c.WriteParam, true, true)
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
	for nclis > 0{
		err := <-clis.errc
		if err != nil {
			return err
		}
		nclis--
	}
	// close clients
	for _, cli := range clis.clients {
		err := close(cli, true)
		if err != nil {
			return err
		}
	}
	return nil
}

func main() {
	c, err := getConfig(os.Args[1])
	if err != nil {
		log.Fatal(err)
	}
	cli, err := connectGpss(c)
	if err != nil {
		log.Fatal(err)
	}
	switch c.Command {
	case "openNoSession":
		err = openNoSession(cli)
	case "openNoOption":
		err = openNoOption(cli)
	case "openNormal":
		err = open(cli, c.WriteParam, insertOperation)
	case "listSchema":
		err = listSchema(cli, c.ListSchemaParam, true)
	case "listSchemaNoSession":
		err = listSchema(cli, c.ListSchemaParam, false)
	case "listTable":
		err = listTable(cli, c.ListTableParam, true)
	case "listTableNoSession":
		err = listTable(cli, c.ListTableParam, false)
	case "describeTable":
		err = describeTable(cli, c.DescribeTableParam, true)
	case "describeTableNoSession":
		err = describeTable(cli, c.DescribeTableParam, false)
	case "insertTable", "insertBitTable", "insertPartialTable":
		err = insert(cli, c.WriteParam, true, true)
	case "doubleInsertTable":
		err = insert(cli, c.WriteParam, true, true)
		if err == nil {
			err = insert(cli, c.WriteParam, true, true)
		}
	case "parallelInsertTable":
		var cli2 *client
		cli2, err = connectGpss(c)
		if err != nil {
			log.Fatal(err)
		}
		clis := newCliList()
		clis.clients = append(clis.clients, cli)
		clis.clients = append(clis.clients, cli2)
		err = clis.parallelInsert(c)
		disconnect(cli2)
	case "abortInsertTable":
		err = insertWithoutClose(cli, c.WriteParam, true, true)
		if err == nil {
			_ = abort(cli)
		}
	case "insertTableNoClose":
		err = insertWithoutClose(cli, c.WriteParam, true, true)
		if err != nil {
			log.Fatal(err)
		} else {
			return
		}
	case "insertTableNoSession":
		err = insert(cli, c.WriteParam, false, true)
	case "insertTableNoRows":
		err = insert(cli, c.WriteParam, true, false)
	case "updateTable":
		err = update(cli, c.WriteParam)
	case "mergeTable":
		err = merge(cli, c.WriteParam)
	case "mergeTableErrorLimit":
		err = open(cli, c.WriteParam, mergeOperation)
		if err != nil {
			break
		}
		// 3 segments, error limit count is 10, 2 error rows in data file
		// So at least 10*3/2 times write operation
		for i := 0; i < 15; i++ {
			err = writeData(cli, c.WriteParam)
			if err != nil {
				break
			}
		}
		err = close(cli, true)
	case "close":
		err = close(cli, true)
	case "closeNoSession":
		err = close(cli, false)
	default:
		log.Fatal("unknown command")
	}
	if err != nil {
		log.Fatal(err)
	}

	disconnect(cli)
}
