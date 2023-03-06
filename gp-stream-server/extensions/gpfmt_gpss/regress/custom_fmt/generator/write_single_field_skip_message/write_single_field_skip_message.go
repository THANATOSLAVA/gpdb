package main

import (
	"bytes"
	"encoding/binary"
	"flag"
	"os"
)

func main() {
	var typz string
	flag.StringVar(&typz, "type", "", "type should be key or value")
	flag.Parse()

	var typeFlag uint16
	if typz == "key" {
		typeFlag = 2
	} else if typz == "value" {
		typeFlag = 1
	} else {
		flag.PrintDefaults()
		os.Exit(1)
	}

	//create file
	file, err := os.Create("/tmp/single_field_skip_message.tbl")
	check(err)
	defer file.Close()

	var headerBuf bytes.Buffer
	headerBuf.WriteString("FK")

	err = binary.Write(&headerBuf, binary.LittleEndian, typeFlag)
	check(err)

	err = binary.Write(&headerBuf, binary.LittleEndian, uint32(1008))
	check(err)

	var componentBuf bytes.Buffer
	componentBuf.WriteString("UC")

	componentBuf.WriteByte(0)
	componentBuf.WriteByte(0)

	err = binary.Write(&componentBuf, binary.LittleEndian, uint32(1000))
	check(err)

	var messageBuffer bytes.Buffer
	messageBuffer.WriteString("abcdefghi\n")

	for i := 0; i < 10; i++ {
		if i == 3 {
			// write the error chunk header
			var errorChunkHeaderBuf bytes.Buffer
			errorChunkHeaderBuf.WriteString("FK")

			err = binary.Write(&errorChunkHeaderBuf, binary.LittleEndian, typeFlag)
			check(err)

			err = binary.Write(&errorChunkHeaderBuf, binary.LittleEndian, uint32(1011))
			check(err)

			_, err = file.Write(errorChunkHeaderBuf.Bytes())
			check(err)

			// write the error component header
			var errorComponentBuf bytes.Buffer
			errorComponentBuf.WriteString("UC")

			errorComponentBuf.WriteByte(0)
			errorComponentBuf.WriteByte(0)

			err = binary.Write(&errorComponentBuf, binary.LittleEndian, uint32(1003))
			check(err)

			_, err = file.Write(errorComponentBuf.Bytes())
			check(err)

			for j := 0; j < 50; j++ {
				_, err = file.Write(messageBuffer.Bytes())
				check(err)
			}

			var errorBuffer bytes.Buffer
			errorBuffer.WriteString("abcdefghi123\n")
			_, err = file.Write(errorBuffer.Bytes())
			check(err)

			for j := 0; j < 49; j++ {
				_, err = file.Write(messageBuffer.Bytes())
				check(err)
			}
		} else {
			// write the chunk header
			_, err = file.Write(headerBuf.Bytes())
			check(err)

			// write the component header
			_, err = file.Write(componentBuf.Bytes())
			check(err)

			// write 100 messages for each component
			for j := 0; j < 100; j++ {
				_, err = file.Write(messageBuffer.Bytes())
				check(err)
			}
		}
		_ = file.Sync()
	}
}

func check(e error) {
	if e != nil {
		panic(e)
	}
}
