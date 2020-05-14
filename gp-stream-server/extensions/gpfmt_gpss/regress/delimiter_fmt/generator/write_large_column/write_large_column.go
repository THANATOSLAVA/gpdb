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
	f, err := os.Create("/tmp/large_column.tbl")
	check(err)
	defer f.Close()

	//delimiter
	delimiter := ",./"
	//write data to file

	var a bytes.Buffer
	for j := 0; j < 1000; j++ {
		a.WriteString("abcdefghijklmnopqrstuvwxyz")
	}
	fmt.Println(a.Len())

	for i := 0; i < 100; i++ {
		_, err = f.Write(magicBuf.Bytes())
		check(err)
		//generate data
		var b bytes.Buffer
		b.WriteString(fmt.Sprint(i))
		b.WriteString(delimiter)
		b.WriteString("false")
		b.WriteString(delimiter)
		b.Write(a.Bytes())
		// generate length bytes
		lengthBuf := new(bytes.Buffer)
		err = binary.Write(lengthBuf, binary.LittleEndian, int32(b.Len()))
		fmt.Println(b.Len())
		fmt.Printf("data length= %d\n", b.Len())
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
