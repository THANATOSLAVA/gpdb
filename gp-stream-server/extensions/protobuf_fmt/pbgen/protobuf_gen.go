package main

import (
	"encoding/binary"
	"encoding/json"
	"io"
	"log"
	"os"

	//nolint:staticcheck
	"github.com/golang/protobuf/jsonpb"
	//nolint:staticcheck
	"github.com/golang/protobuf/proto"
	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
)

var magic = [4]byte{0x78, 0x56, 0x34, 0x12}

func main() {
	if len(os.Args) < 3 {
		log.Println("Usage:", os.Args[0], "infile outfile")
		return
	}

	fin, err := os.Open(os.Args[1])
	if err != nil {
		log.Fatal(err)
	}
	defer fin.Close()

	fout, err := os.Create(os.Args[2])
	if err != nil {
		log.Fatal(err)
	}
	defer fout.Close()

	unmarshaler := jsonpb.Unmarshaler{}
	dec := json.NewDecoder(fin)
	for {
		var row api.Row
		err = unmarshaler.UnmarshalNext(dec, &row)

		if err == io.EOF {
			break
		} else if err != nil {
			log.Fatal(err)
		}
		data, err := proto.Marshal(&row)
		if err != nil {
			log.Fatal(err)
		}
		_, err = fout.Write(magic[:])
		if err != nil {
			log.Fatal(err)
		}

		l := len(data)
		err = binary.Write(fout, binary.LittleEndian, uint32(l))
		if err != nil {
			log.Fatal(err)
		}
		_, err = fout.Write(data)
		if err != nil {
			log.Fatal(err)
		}
	}
}
