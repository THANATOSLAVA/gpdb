package main

import (
	"bytes"
	"os"
)

func main() {
	//create file
	f, err := os.Create("data/large_row_data.tbl")
	check(err)
	defer f.Close()

	//column data
	var b bytes.Buffer
	b.WriteString("abc\n")
	b.WriteString("bcd\n")
	b.WriteString("cde\n")
	b.WriteString("def\n")
	b.WriteString("efg\n")
	b.WriteString("fgh\\200\n")
	b.WriteString("ghi\n")
	b.WriteString("hij\n")
	b.WriteString("ijk\n")
	b.WriteString("jkl\n")
	b.WriteString("klm\n")

	for i := 0; i < 10000; i++ {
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
