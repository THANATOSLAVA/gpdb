package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io/ioutil"
	"os"
)

func main() {
	//generate magic bytes
	var magicBuf bytes.Buffer
	var b bytes.Buffer
	var fileData []byte
	inputFile := ""
	//create file
	f, err := os.Create("data/json_with_enter.tbl")
	check(err)
	defer f.Close()

	magicBuf.WriteString("NOSJ")

	for i := 0; i < 1; i++ {
		_, err = f.Write(magicBuf.Bytes())
		check(err)
		// generate length bytes
		lengthBuf := new(bytes.Buffer)
		if inputFile != "" {
			fileData, err = ioutil.ReadFile(inputFile)
			check(err)
			err = binary.Write(lengthBuf, binary.LittleEndian, int32(len(fileData)))
			check(err)
			_, err = f.Write(lengthBuf.Bytes())
			check(err)
			_, err = f.Write(fileData)
			check(err)
		} else {
			//column data
			b.WriteString(fmt.Sprint("{\n"))
			b.WriteString(fmt.Sprintf("	\"a\": %d,\n", i))
			b.WriteString(fmt.Sprint("	\"b\": \"abc\",\n"))
			b.WriteString(fmt.Sprint("	\"c\":{\n"))
			b.WriteString(fmt.Sprintf("		\"d\": %d\n", i+1))
			b.WriteString(fmt.Sprint("	}\n"))
			b.WriteString(fmt.Sprint("}\n"))

			err = binary.Write(lengthBuf, binary.LittleEndian, int32(b.Len()))
			check(err)
			_, err = f.Write(lengthBuf.Bytes())
			check(err)
			_, err = f.Write(b.Bytes())
			check(err)

		}

		f.Sync()
	}
}

func check(e error) {
	if e != nil {
		panic(e)
	}
}
