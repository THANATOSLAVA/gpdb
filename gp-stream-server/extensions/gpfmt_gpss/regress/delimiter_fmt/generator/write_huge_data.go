package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
)

func main() {
	//generate magic bytes
	var magicBuf bytes.Buffer
	magicBuf.WriteString("ED")
	magicBuf.WriteByte(0)
	magicBuf.WriteByte(0)
	//create file
	f, err := os.Create("data/huge_data.tbl")
	check(err)
	defer f.Close()

	//delimiter
	delimiter := ",./"
	//column data
	var b bytes.Buffer
	b.WriteString(fmt.Sprint(1))
	b.WriteString(delimiter)
	b.WriteString(fmt.Sprint("false"))
	b.WriteString(delimiter)
	for j := 0; j < 100; j++ {
		b.WriteString("abcdefghijklmnopqrstuvwxyz")
	}

	for i := 0; i < 1024*1024; i++ {
		_, err = f.Write(magicBuf.Bytes())
		check(err)
		// generate length bytes
		lengthBuf := new(bytes.Buffer)
		err = binary.Write(lengthBuf, binary.LittleEndian, int32(b.Len()))
		check(err)
		_, err = f.Write(lengthBuf.Bytes())
		check(err)
		_, err = f.Write(b.Bytes())
		check(err)
	}
	f.Sync()
}

func check(e error) {
	if e != nil {
		panic(e)
	}
}
