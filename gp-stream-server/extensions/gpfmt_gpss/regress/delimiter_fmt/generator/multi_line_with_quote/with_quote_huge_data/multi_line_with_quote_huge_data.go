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
	f, err := os.Create("data/multi_line_with_quote_huge_data.tbl")
	check(err)
	defer f.Close()

	delimiter := ";"
	eol := "*\n"
	quote := "&"

	_, err = f.Write(magicBuf.Bytes())
	check(err)

	var b bytes.Buffer
	b.WriteString(quote)
	b.WriteString(fmt.Sprint(1))
	b.WriteString(quote)
	b.WriteString(delimiter)
	b.WriteString(quote)
	b.WriteString("false")
	b.WriteString(quote)
	b.WriteString(delimiter)
	b.WriteString(quote)
	for j := 0; j < 100; j++ {
		b.WriteString("abcdefghijklmnopqrstuvwxyz")
	}
	b.WriteString(quote)
	b.WriteString(eol)

	lengthBuf := new(bytes.Buffer)
	err = binary.Write(lengthBuf, binary.LittleEndian, int32(b.Len()*512*1024))
	fmt.Printf("data length= %d\n", b.Len()*512*1024)
	check(err)
	_, err = f.Write(lengthBuf.Bytes())
	check(err)

	for i := 0; i < 512*1024; i++ { // we only can write less than 4G data for a header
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
