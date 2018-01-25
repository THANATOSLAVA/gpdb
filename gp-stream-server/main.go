package main

import (
	"fmt"
	"os"

	"github.com/greenplum-db/gpss/controller"
	"github.com/greenplum-db/gpss/gpdb"

	_ "net/http/pprof"

	_ "github.com/pf-qiu/pq"
)

func main() {
	if len(os.Args) <= 2 {
		fmt.Printf("Usage: %s [GrpcListenAddr]:GrpcListenPort GpfdistListenAddress\n", os.Args[0])
		return
	}
	controller.GpfdistAddress = os.Args[2]
	gpdb.StartGpfdist()
	controller.Run(os.Args[1])
}
