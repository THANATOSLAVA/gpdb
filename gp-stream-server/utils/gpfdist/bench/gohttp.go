package main

import (
	"math/rand"
	"net/http"
)

var data []byte
var size int

func init() {
	size = 10000
	data = make([]byte, size)
	for i := range data {
		data[i] = byte(rand.Intn(256))
	}
}

func main() {
	http.HandleFunc("/", HelloServer)
	http.ListenAndServe(":8080", nil)
}

func HelloServer(w http.ResponseWriter, r *http.Request) {
	w.Write(data)
}
