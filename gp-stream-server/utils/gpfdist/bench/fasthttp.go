package main

import (
	"github.com/valyala/fasthttp"
	"math/rand"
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

	fserver := &fasthttp.Server{
		Handler: requestHandler,
	}
	fserver.ListenAndServe(":8081")
}

func requestHandler(ctx *fasthttp.RequestCtx) {
	if !ctx.Request.Header.IsGet() {
		ctx.Error("Bad Request", fasthttp.StatusBadRequest)
	}
	ctx.Write(data)
}
