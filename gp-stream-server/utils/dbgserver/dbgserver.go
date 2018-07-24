package dbgserver

import (
	"fmt"
	"net"
	"net/http"
	"net/http/pprof"
	"strings"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
)

type DebugServer struct {
}

func (server *DebugServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/debug/pprof/") {
		if strings.HasPrefix(r.URL.Path, "/debug/pprof/profile") {
			pprof.Profile(w, r)
			return
		}
		pprof.Index(w, r)
		return
	}
	http.NotFound(w, r)
}
func StartDebugServer(port int) {
	lis, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%v", port))
	gplog.FatalOnError(err)
	server := http.Server{
		Handler: &DebugServer{},
	}
	go server.Serve(lis)
}
