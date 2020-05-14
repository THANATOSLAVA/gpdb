package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
)

func main() {
	//generate magic bytes
	//var magic int32 = 0x21345678
	var magicBuf bytes.Buffer
	magicBuf.WriteString("ED")
	magicBuf.WriteByte(0)
	magicBuf.WriteByte(0)
	//create file
	f, err := os.Create("/tmp/partial_null_columns.tbl")
	check(err)
	defer f.Close()
	//delimiter
	delimiter := "xx"
	//write data to file

	for i := 0; i < 1; i++ {
		fmt.Println("maginc buffer %u", magicBuf.Bytes())
		_, err = f.Write(magicBuf.Bytes())
		check(err)
		//generate data
		var b bytes.Buffer
		b.WriteString(fmt.Sprint(i + 1))
		b.WriteString(delimiter)
		b.WriteString(fmt.Sprint(i + 1))
		b.WriteString(delimiter)

		// generate length bytes
		lengthBuf := new(bytes.Buffer)
		err = binary.Write(lengthBuf, binary.LittleEndian, int32(b.Len()))
		check(err)
		_, err = f.Write(lengthBuf.Bytes())
		check(err)
		_, err = f.Write(b.Bytes())
		fmt.Printf("data %v=\n", b.Bytes())
		check(err)
		_ = f.Sync()
	}
	for i := 0; i < 1; i++ {
		fmt.Println("maginc buffer %u", magicBuf.Bytes())
		_, err = f.Write(magicBuf.Bytes())
		check(err)
		//generate data
		var b bytes.Buffer
		b.WriteString(fmt.Sprint(i + 1))
		b.WriteString(delimiter)
		b.WriteString(delimiter)
		b.WriteString(fmt.Sprint(i + 1))

		// generate length bytes
		lengthBuf := new(bytes.Buffer)
		err = binary.Write(lengthBuf, binary.LittleEndian, int32(b.Len()))
		check(err)
		_, err = f.Write(lengthBuf.Bytes())
		check(err)
		_, err = f.Write(b.Bytes())
		fmt.Printf("data %v=\n", b.Bytes())
		check(err)
		_ = f.Sync()
	}
	for i := 0; i < 1; i++ {
		fmt.Println("maginc buffer %u", magicBuf.Bytes())
		_, err = f.Write(magicBuf.Bytes())
		check(err)
		//generate data
		var b bytes.Buffer
		b.WriteString(delimiter)
		b.WriteString(fmt.Sprint(i + 1))
		b.WriteString(delimiter)
		b.WriteString(fmt.Sprint(i + 1))

		// generate length bytes
		lengthBuf := new(bytes.Buffer)
		err = binary.Write(lengthBuf, binary.LittleEndian, int32(b.Len()))
		check(err)
		_, err = f.Write(lengthBuf.Bytes())
		check(err)
		_, err = f.Write(b.Bytes())
		fmt.Printf("data %v=\n", b.Bytes())
		check(err)
		_ = f.Sync()
	}
}

func check(e error) {
	if e != nil {
		panic(e)
	}
}
