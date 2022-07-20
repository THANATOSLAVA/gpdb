package main

import (
	"encoding/binary"
	"encoding/json"
	"io/ioutil"
	"math/rand"
	"os"
	"time"

	//nolint:staticcheck
	"github.com/golang/protobuf/proto"
	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
)

import google_protobuf1 "github.com/golang/protobuf/ptypes/timestamp"

const (
	MagicNumber = 0x12345678
)

type Column struct {
	Name string
	Type string
}

type Config struct {
	Schemas         []Column
	RowCount        int
	TextColumnSizes map[string]int
	Values          []string
}

var dateBoundary = []int32{
	-2440588,
	0,
	17546,
}

var tsBoundary = [][2]int64{
	{-9222425352055, 224192000}, //-infinity
	{-210866803200, 123456000},  //-(2440588 * 86400)
	{1515985791, 234567000},
	{9224318721654, 775806000}, //infinity
	{9224318721654, 775807000}, //0x7FFFFFFFFFFFFFFF/1000000 + (2451545-2440588)*86400,
}

func GetConfig(file string) (*Config, error) {
	content, err := ioutil.ReadFile(file)
	if err != nil {
		return nil, err
	}
	config := &Config{}
	err = json.Unmarshal(content, config)
	return config, err
}

func LargeString(random *rand.Rand, array []byte) error {
	size := len(array)
	len := 100
	base := make([]byte, len)
	for i := 0; i < len; i++ {
		base[i] = byte(random.Int31()%94 + 32)
	}
	cnt := 0
	for cnt < size-len {
		slice := array[cnt : cnt+len]
		copy(slice, base)
		cnt += len
	}
	for ; cnt < size; cnt++ {
		array[cnt] = byte(random.Int31()%94 + 32)
	}
	return nil
}

func fillBinary(random *rand.Rand, buf []byte) {
	size := len(buf)

	for i := 0; i < size; i++ {
		buf[i] = byte(random.Int31() & 0xFF)
	}
}

func GenerateData(config *Config, file string) error {
	random := rand.New(rand.NewSource(time.Now().UnixNano()))

	f, err := os.Create(file)
	if err != nil {
		return err
	}

	values := config.Values
	for i := 0; i < config.RowCount; i++ {
		var rowData []byte
		row := &api.Row{}
		for j := 0; j < len(config.Schemas); j++ {
			schema := config.Schemas[j]
			column := &api.DBValue{}
			switch schema.Type {
			case "int16":
				column.DBType = &api.DBValue_Int32Value{Int32Value: random.Int31() >> 16}
			case "int32":
				column.DBType = &api.DBValue_Int32Value{Int32Value: random.Int31()}
			case "int64":
				column.DBType = &api.DBValue_Int64Value{Int64Value: random.Int63()}
			case "string":
				column.DBType = &api.DBValue_StringValue{StringValue: ""}
				if size, ok := config.TextColumnSizes[schema.Name]; ok {
					txt := ""
					if size < 10000 {
						for k := 0; k < size; k++ {
							txt += string(random.Int31()%94 + 32)
						}
					} else {
						array := make([]byte, size)
						_ = LargeString(random, array)
						txt = string(array)
					}
					column.DBType = &api.DBValue_StringValue{StringValue: txt}
				}
			case "bytea":
				if size, ok := config.TextColumnSizes[schema.Name]; ok {
					if i == 0 {
						array := make([]byte, 0)
						column.DBType = &api.DBValue_BytesValue{BytesValue: array}
						break
					}
					array := make([]byte, size)
					fillBinary(random, array)
					column.DBType = &api.DBValue_BytesValue{BytesValue: array}
				} else {
					panic(!ok)
				}
			case "date":
				column.DBType = &api.DBValue_Int32Value{Int32Value: dateBoundary[i%len(dateBoundary)]}
			case "timestamp_boundary":
				ts := new(google_protobuf1.Timestamp)
				ts.Seconds = tsBoundary[i%len(tsBoundary)][0]
				ts.Nanos = int32(tsBoundary[i%len(tsBoundary)][1])
				column.DBType = &api.DBValue_TimeStampValue{TimeStampValue: ts}
			case "timestamp":
				sample := time.Date(2019, 1, 1, 0, 0, 0, 0, time.UTC)
				ts := &google_protobuf1.Timestamp{
					Seconds: sample.Unix(),
					Nanos:   int32(sample.Nanosecond()),
				}
				column.DBType = &api.DBValue_TimeStampValue{TimeStampValue: ts}
			case "other":
				column.DBType = &api.DBValue_OtherValue{OtherValue: values[i%len(values)]}
			}
			row.Columns = append(row.Columns, column)
		}
		data, err := proto.Marshal(row)
		if err != nil {
			return err
		}
		magicNumber := make([]byte, 4)
		binary.LittleEndian.PutUint32(magicNumber, MagicNumber)
		lendata := make([]byte, 4)
		binary.LittleEndian.PutUint32(lendata, uint32(len(data)))
		rowData = append(rowData, magicNumber...)
		rowData = append(rowData, lendata...)
		rowData = append(rowData, data...)

		_, err = f.Write(rowData)
		if err != nil {
			return err
		}
	}
	f.Close()

	return nil
}

func main() {
	// array := make([]byte, 100)
	// random := rand.New(rand.NewSource(time.Now().UnixNano()))
	// LargeString(random, array)
	// fmt.Println(array)
	config, err := GetConfig(os.Args[1])
	if err != nil {
		panic(err)
	}
	if err := GenerateData(config, os.Args[2]); err != nil {
		panic(err)
	}
}
