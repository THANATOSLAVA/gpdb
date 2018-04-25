package gpfdist

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/binary"
	"fmt"
	"io/ioutil"
	"log"
	"net"
	"net/http"
	"strings"

	"github.com/greenplum-db/gpss/server/controller"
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
			w.Header()["X-GP-PROTO"] = []string{"1"}

			// gpfdist meta 'D': 1
			// gpfdist length: 4
			// protobuf magic: 4
			// protobuf length: 4
			header := make([]byte, 13)
			for rows := range c {
				for _, data := range rows {
					header[0] = 'D'
					binary.BigEndian.PutUint32(header[1:], uint32(len(data)+8))
					binary.LittleEndian.PutUint32(header[5:], uint32(customFormatMagic))
					binary.LittleEndian.PutUint32(header[9:], uint32(len(data)))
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
			header[0] = 'D'
			binary.BigEndian.PutUint32(header[1:], 0)
			_, e := w.Write(header[0:5])
			if e != nil {
				http.Error(w, e.Error(), 500)
				return
			}

			log.Printf("gpfdist: end request %s %s\n", segid, key)
		}
	} else {
		http.NotFound(w, r)
	}
}

func StartGpfdist(conf *controller.Config) {
	var lis net.Listener
	var err error

	if controller.GpfdistEncrypted {
		cert, err := tls.LoadX509KeyPair(conf.Gpfdist.Encryption.CertFile, conf.Gpfdist.Encryption.KeyFile)
		if err != nil {
			log.Fatalf("could not load TLS keys for gpfdist: %v", err.Error())
		}
		certPool := x509.NewCertPool()
		ca, err := ioutil.ReadFile(conf.Gpfdist.Encryption.CAFile)
		if err != nil {
			log.Fatalf("could not read ca file for gpfdist: %v", err.Error())
		}
		if ok := certPool.AppendCertsFromPEM(ca); !ok {
			log.Fatalf("could not append ca for gpfdist")
		}
		tlsConfig := &tls.Config{
			ClientAuth:   tls.NoClientCert,
			Certificates: []tls.Certificate{cert},
			ClientCAs:    certPool,
		}
		lis, err = tls.Listen("tcp", controller.GpfdistAddress, tlsConfig)
	} else {
		lis, err = net.Listen("tcp", controller.GpfdistAddress)
	}
	if err != nil {
		log.Fatalln(err)
	}

	prefix := fmt.Sprintf("/%s/", controller.GpssPrefix)
	http.HandleFunc(prefix, gpfdist)
	go http.Serve(lis, nil)
}
