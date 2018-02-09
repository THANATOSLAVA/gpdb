package main

import (
	"bufio"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"io/ioutil"
	"log"
	"os"
	"path"
	"strings"

	"github.com/golang/protobuf/proto"
	"github.com/greenplum-db/gpss/api"
	"golang.org/x/net/context"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
)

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
	Table           string
	TableData       tableData
	ColumnNames     []string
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

var conf config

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
		ca_f := path.Join(c.CertPath, "ca.crt")
		certificate, err := tls.LoadX509KeyPair(ccrt, ckey)
		if err != nil {
			log.Fatalf("could not load client TLS keys: %v", err.Error())
		}
		certPool := x509.NewCertPool()
		ca, err := ioutil.ReadFile(ca_f)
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
		conn, err = grpc.Dial(address, grpc.WithInsecure())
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

func listSchema(cli *client, param listSchemaParam, hasSession bool) error {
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
			&api.DescribeTableRequest{Session: cli.session, TableName: fmt.Sprintf("%s.%s", param.Schema, param.Table)})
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

func open(cli *client, table string, names []string, operation api.Operation, errLimitCount int32, errLimitPercent int32) error {
	openRequest := &api.OpenRequest{
		Session:     cli.session,
		TableName:   table,
		ColumnNames: names,
		Operation:   operation,
		Option: &api.OpenOption{
			ErrorLimitCount:      int64(errLimitCount),
			ErrorLimitPercentage: errLimitPercent,
		},
	}
	_, err := cli.gpssClient.Open(context.Background(), openRequest)
	return err
}

func openNoSession(cli *client) error {
	openRequest := &api.OpenRequest{}
	_, err := cli.gpssClient.Open(context.Background(), openRequest)
	return err
}

func openNoOption(cli *client, table string, names []string) error {
	openRequest := &api.OpenRequest{
		Session:     cli.session,
		TableName:   table,
		ColumnNames: names,
		Operation:   api.Operation_Insert,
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
	cli.gpssClient.Disconnect(context.Background(), cli.session)
	return err
}

func write(cli *client, param writeParam, hasSession bool, hasRows bool) error {
	//open
	if err := open(cli, param.Table, param.ColumnNames, api.Operation_Insert, param.ErrLimitCount, param.ErrLimitPercent); err != nil {
		return err
	}

	//write
	var data []*api.RowData

	if param.TableData.File != "" {
		f, err := os.Open(fmt.Sprintf("file/%s", param.TableData.File))
		if err != nil {
			return err
		}
		defer f.Close()
		rd := bufio.NewReader(f)
		for {
			var num int32
			row := &api.Row{}
			column := &api.DBValue{}
			line, err := rd.ReadString('\n')
			if err != nil {
				break
			}
			line = strings.TrimRight(line, "\n")
			_, err = fmt.Sscanf(line, "%d", &num)
			if err != nil {
				column.DBType = &api.DBValue_StringValue{line}
			} else {
				column.DBType = &api.DBValue_Int32Value{num}
			}
			row.Columns = append(row.Columns, column)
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
					column.DBType = &api.DBValue_Int32Value{1}
				case "string":
					column.DBType = &api.DBValue_StringValue{"abc"}
				case "bit":
					column.DBType = &api.DBValue_StringValue{"1010101010"}
				case "null":
					column.DBType = &api.DBValue_NullValue{}
				}
				row.Columns = append(row.Columns, column)
			}

			rawdata, _ := proto.Marshal(row)
			data = append(data, &api.RowData{Data: rawdata})
		}
	}

	var err error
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

	//close
	close(cli, true)

	return err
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
		err = openNoOption(cli, c.WriteParam.Table, c.WriteParam.ColumnNames)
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
	case "writeTable", "writeBitTable", "writePartialTable":
		err = write(cli, c.WriteParam, true, true)
	case "writeTableNoSession":
		err = write(cli, c.WriteParam, false, true)
	case "writeTableNoRows":
		err = write(cli, c.WriteParam, true, false)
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

}
