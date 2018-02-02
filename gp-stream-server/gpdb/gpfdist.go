package gpdb

import (
	"encoding/binary"
	"fmt"
	"log"
	"net"
	"net/http"
	"strings"

	"github.com/greenplum-db/gpss/controller"
)

const (
	customFormatMagic = 0x12345678
)

func gpfdist(w http.ResponseWriter, r *http.Request) {
	log.Printf("gpfdist: %s:%s %s\n", r.RemoteAddr, r.Method, r.URL.Path)
	if r.Method != "GET" {
		http.Error(w, "Bad Request", 400)
		return
	}

	segid := r.Header.Get("X-GP-SEGMENT-ID")
	prefix := fmt.Sprintf("/%s/", controller.GpssPrefix)
	if strings.HasPrefix(r.URL.Path, prefix) {
		key := r.URL.Path[len(prefix):]

		c, isFind := controller.GetSessionManager().GetChannel(key)
		if !isFind {
			http.NotFound(w, r)
		} else {
			w.Header()["X-GPFDIST-VERSION"] = []string{"GO 1.0"}
			w.Header()["X-GP-PROTO"] = []string{"0"}

			header := make([]byte, 8)
			for rows := range c {
				for _, data := range rows {
					binary.LittleEndian.PutUint32(header, uint32(customFormatMagic))
					binary.LittleEndian.PutUint32(header[4:], uint32(len(data)))
					_, e := w.Write(header)
					if e != nil {
						http.Error(w, e.Error(), 500)
						return
					}

					_, e = w.Write(data)
					if e != nil {
						http.Error(w, e.Error(), 500)
						return
					}
				}
			}

			log.Printf("gpfdist: end request %s %s\n", segid, key)
		}
	} else {
		http.NotFound(w, r)
	}
}

func StartGpfdist() {
	lis, err := net.Listen("tcp", controller.GpfdistAddress)
	if err != nil {
		log.Fatalln(err)
	}
	prefix := fmt.Sprintf("/%s/", controller.GpssPrefix)
	http.HandleFunc(prefix, gpfdist)
	go http.Serve(lis, nil)
}
