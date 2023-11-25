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
	f, err := os.Create("/tmp/header_length_smaller_than_real.tbl")
	check(err)
	defer f.Close()
	//delimiter
	delimiter := "//"

	var b bytes.Buffer
	b.WriteString("true")
	b.WriteString(delimiter)
	b.WriteString(fmt.Sprint(4.33))
	b.WriteString(delimiter)
	b.WriteString("2/8/1999")
	b.WriteString(delimiter)
	b.WriteString("12345")

	fmt.Println("maginc buffer %u", magicBuf.Bytes())
	_, err = f.Write(magicBuf.Bytes())
	check(err)
	lengthBuf := new(bytes.Buffer)
	// real length is 27, but we write 24
	// gpdb will treat the left bytes along with the head part of next block as a block header
	// this will trigger a magic number check error
	err = binary.Write(lengthBuf, binary.LittleEndian, int32(b.Len()-3))
	fmt.Printf("length %d\n", b.Len())
	check(err)
	_, err = f.Write(lengthBuf.Bytes())
	check(err)
	_, err = f.Write(b.Bytes())
	fmt.Printf("data %v=\n", b.Bytes())
	check(err)

	//another block
	_, err = f.Write(magicBuf.Bytes())
	check(err)
	lengthBuf.Reset()
	err = binary.Write(lengthBuf, binary.LittleEndian, int32(b.Len()))
	fmt.Printf("length %d\n", b.Len())
	check(err)
	_, err = f.Write(lengthBuf.Bytes())
	check(err)
	_, err = f.Write(b.Bytes())
	fmt.Printf("data %v=\n", b.Bytes())
	check(err)

	_ = f.Sync()
}

func check(e error) {
	if e != nil {
		panic(e)
	}
}
