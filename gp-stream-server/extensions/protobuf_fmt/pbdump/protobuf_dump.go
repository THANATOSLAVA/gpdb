package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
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

func read(f *os.File, n int) []byte {
	data := make([]byte, n)
	r, err := f.Read(data)
	if err == io.EOF {
		os.Exit(0)
	} else if err != nil {
		log.Fatal(err)
	}

	if n != r {
		log.Fatal("Unexpected stream ", n, r)
	}

	return data
}

func main() {
	if len(os.Args) < 3 {
		log.Println("Usage: ", os.Args[0], "infile outfile")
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

	for {
		m := read(fin, 4)

		if !bytes.Equal(m, magic[:]) {
			log.Fatal("Invalid magic")
		}

		l := read(fin, 4)
		lenValue := binary.LittleEndian.Uint32(l)

		data := read(fin, int(lenValue))

		var row api.Row
		err = proto.Unmarshal(data, &row)
		if err != nil {
			log.Fatal(err)
		}

		marshler := jsonpb.Marshaler{}
		err = marshler.Marshal(fout, &row)

		if err != nil {
			log.Fatal(err)
		}

		fmt.Fprintln(fout)
	}
}
