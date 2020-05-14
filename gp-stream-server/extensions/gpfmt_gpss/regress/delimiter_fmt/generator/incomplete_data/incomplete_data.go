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
	f, err := os.Create("/tmp/incomplete_data.tbl")
	check(err)
	defer f.Close()
	//delimiter
	delimiter := ";;;"
	//write data to file

	for i := 0; i < 2; i++ {
		_, err = f.Write(magicBuf.Bytes())
		check(err)
		//generate data
		var b bytes.Buffer
		b.WriteString(fmt.Sprint(i))
		b.WriteString(delimiter)
		b.WriteString("x")
		// generate length bytes
		lengthBuf := new(bytes.Buffer)
		err = binary.Write(lengthBuf, binary.LittleEndian, int32(b.Len()))
		check(err)
		_, err = f.Write(lengthBuf.Bytes())
		check(err)
		_, err = f.Write(b.Bytes())
		check(err)
	}
	_, err = f.Write(magicBuf.Bytes())
	check(err)
	lengthBuf := new(bytes.Buffer)
	_ = binary.Write(lengthBuf, binary.LittleEndian, int32(10))
	_, err = f.Write(lengthBuf.Bytes())
	check(err)
	_ = f.Sync()
}

func check(e error) {
	if e != nil {
		panic(e)
	}
}
