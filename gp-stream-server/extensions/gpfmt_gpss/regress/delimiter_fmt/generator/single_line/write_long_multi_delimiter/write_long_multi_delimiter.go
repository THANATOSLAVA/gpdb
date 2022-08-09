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
	f, err := os.Create("/tmp/long_multi_delimiter.tbl")
	check(err)
	defer f.Close()

	//delimiter
	delimiter := "abcdefghijklmnopqrstuvwxyz,abcdefghijklmnopqrstuvwxyz,"
	//write data to file

	for i := 0; i < 200; i++ {
		_, err = f.Write(magicBuf.Bytes())
		check(err)
		//generate data
		var b bytes.Buffer
		b.WriteString("false")
		b.WriteString(delimiter)
		b.WriteString(fmt.Sprint(4.33))
		b.WriteString(delimiter)
		b.WriteString("abcde")
		b.WriteString(delimiter)
		b.WriteString("01-08-1998")
		// generate length bytes
		lengthBuf := new(bytes.Buffer)
		err = binary.Write(lengthBuf, binary.LittleEndian, int32(b.Len()))
		check(err)
		_, err = f.Write(lengthBuf.Bytes())
		check(err)
		_, err = f.Write(b.Bytes())
		check(err)
	}
	_ = f.Sync()
}

func check(e error) {
	if e != nil {
		panic(e)
	}
}
