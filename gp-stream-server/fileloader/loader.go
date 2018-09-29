package main

import (
	"context"
	"encoding/csv"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"strings"
	"time"

	"github.com/golang/protobuf/proto"
	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
	"google.golang.org/grpc"
)

var configFile string
var blockSize = 1000

func main() {
	start := time.Now()
	flag.Usage = func() {
		fmt.Printf("Usage: loader config_file\n")
		flag.PrintDefaults()
	}
	flag.Parse()
	if len(flag.Args()) < 1 {
		log.Fatal("Config file must be provided.")
	}
	configFile = flag.Args()[0]
	readConfig(configFile)
	checkConfig(config)

	//set default block size
	if config.Gpload.Output.BlockSize > 0 {
		blockSize = config.Gpload.Output.BlockSize
	}
	log.Println("Successfully read config file.")
	//create file reader
	fName := config.Gpload.Input.Source.File[0]
	fr, err := os.Open(fName)
	handleError(fmt.Sprintf("Open file \"%v\" failed.", fName), err)
	defer fr.Close()
	r := csv.NewReader(fr)

	// connect to database
	addr := fmt.Sprintf("%v:%v", config.GpssHost, config.GpssPort)
	conn, err := grpc.Dial(addr, grpc.WithInsecure())
	password, _ := os.LookupEnv("PGPASSWORD")
	client := api.NewGpssClient(conn)
	req := &api.ConnectRequest{
		Host:     config.Host,
		Port:     int32(config.Port),
		Username: config.User,
		Password: password,
		DB:       config.Database,
	}
	session, err := client.Connect(context.Background(), req)
	handleError(fmt.Sprintf("Connect to database \"%v\" failed, please check configuration.", config.Database), err)
	log.Printf("Successfully connect to database,and session ID is %v.\n", session.ID)
	defer client.Disconnect(context.Background(), session)

	var schema, table string
	parts := strings.Split(config.Gpload.Output.Table, ".")
	if len(parts) == 1 {
		schema = "public"
		table = parts[0]
	} else if len(parts) == 2 {
		schema = parts[0]
		table = parts[1]
	} else {
		log.Fatalln("Invalid table name: \"%v.\"", config.Gpload.Output.Table)
	}

	//describe table
	desReq := &api.DescribeTableRequest{
		Session:    session,
		SchemaName: schema,
		TableName:  table,
	}
	tableCols, err := client.DescribeTable(context.Background(), desReq)
	handleError(fmt.Sprintf("Failed to Describe table \"%v\".", table), err)

	colNames := []string{}
	for key := range config.Gpload.Input.Columns {
		colNames = append(colNames, key)
	}
	//open a table request
	openReq := &api.OpenRequest{
		Session:    session,
		TableName:  table,
		SchemaName: schema,
		Option: &api.OpenRequest_InsertOption{
			InsertOption: &api.InsertOption{
				InsertColumns: colNames,
			},
		},
	}
	_, err = client.Open(context.Background(), openReq)
	handleError(fmt.Sprintf("Failed to open table \"%v\".", table), err)
	//insert data
	log.Println("Writing data to table.")
	writeReq := &api.WriteRequest{
		Session: session,
	}

	r.Comma = rune(config.Gpload.Input.Delimiter[0])

	lineCount := 0
	data := make([]*api.RowData, 0, blockSize)
	for {
		//read record from csv file
		record, err := r.Read()
		if err == io.EOF {
			if lineCount%blockSize != 0 {
				write(client, writeReq, data)
			}

			break
		}
		handleError(fmt.Sprintf("Failed to read the %vth record.", lineCount), err)
		lineCount++
		//construct data
		row := &api.Row{}
		colCount := 0
		for _, col := range tableCols.Columns {
			column := &api.DBValue{}
			if _, exist := config.Gpload.Input.Columns[col.Name]; exist {
				column.DBType = &api.DBValue_OtherValue{
					OtherValue: record[colCount],
				}
				colCount++
			} else {
				column.DBType = &api.DBValue_NullValue{}
			}
			row.Columns = append(row.Columns, column)
		}
		rawdata, _ := proto.Marshal(row)
		data = append(data, &api.RowData{Data: rawdata})
		//wirte data
		if lineCount%blockSize == 0 {
			write(client, writeReq, data)
			data = data[:0]
		}
	}

	//close a table
	closeReq := &api.CloseRequest{
		Session: session,
	}
	_, err = client.Close(context.Background(), closeReq)
	handleError("Failed to close the connection to table.", err)
	log.Printf("Totally writed %v records into table \"%v\".", lineCount, table)
	//Done
	log.Printf("Finished! The total cost is %v seconds.", time.Now().Sub(start).Seconds())
}

func write(client api.GpssClient, writeReq *api.WriteRequest, data []*api.RowData) {

	writeReq.Rows = data
	_, err := client.Write(context.Background(), writeReq)
	handleError("Failed write record to table", err)
}

func handleError(msg string, err error) {
	if err != nil {
		log.Println(msg)
		log.Fatal(err)
	}
}

func checkConfig(config Config) {
	if config.Database == "" {
		log.Fatal("Empty DATABASE!")
	}
	if config.User == "" {
		log.Fatal("Empty USER!")
	}
	if config.Host == "" {
		log.Fatal("Empty HOST!")
	}
	if config.Port == 0 {

		log.Fatal("Empty PORT!")
	}
	if config.GpssHost == "" {
		log.Fatal("Empty GPSSHOST!")
	}
	if config.GpssPort == 0 {
		log.Fatal("Empty GPSSPORT!")
	}
	if len(config.Gpload.Input.Source.File) == 0 {
		log.Fatal("Empty GPLOAD.INPUT.SOURCE.FILE!")
	}

	if len(config.Gpload.Input.Columns) == 0 {
		log.Fatal("Empty GPLOAD.INPUT.SOURCE.COLUMNS!")
	}
	if config.Gpload.Output.Table == "" {
		log.Fatal("Empty GPLOAD.OUTPUT.TABLE!")
	}
}
