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
	argc := len(os.Args)
	if argc <= 2 {
		fmt.Printf("Usage: %s [GrpcListenAddr]:GrpcListenPort GpfdistListenAddress\n", os.Args[0])
		return
	}
	controller.GpfdistAddress = os.Args[2]
	gpdb.StartGpfdist()

	if argc == 3 {
		controller.Run(os.Args[1], "", "")
	} else if argc == 5 {
		controller.Run(os.Args[1], os.Args[3], os.Args[4])
	}
}
