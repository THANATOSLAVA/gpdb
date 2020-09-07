package controller

import (
	"net/http"

	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/utils/util"
	"github.com/pkg/errors"
	prom "github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// this file is for prometheus server
// usage:
//  RunPrometheusServer() returns an http server which handles prometheus request.
//  The route "{address_in_config}/metrics" will be served.

const (
	route = "/metrics" // prometheus default route
)

// errors
var (
	errAddressInvalid = errors.New("listen address is invalid")
)

// processCollector is a collector for gpss process
var processCollector = prom.NewProcessCollector(prom.ProcessCollectorOpts{
	ReportErrors: true,
	Namespace:    gpss.ProgramNameGpss,
})

// PromOptions is options to init PromServer
type PromOptions struct {
	Address   string
	Collector prom.Collector

	// internal use
	// if disable process collector
	// for MacOS, the process Collector can't work
	// set this to true when run tests on MacOS
	disableProcessCollector bool
}

func disableProcessCollector(opts *PromOptions) {
	opts.disableProcessCollector = true
}

// RunPrometheusServer runs a Prometheus Server without blocking.
func RunPrometheusServer(opts *PromOptions) (err error) {
	defer func() { err = util.ErrWrap(err, "RunPrometheusServer failed") }()
	server, err := newPromServer(opts)
	if nil != err {
		return
	}
	server.goServe()
	return nil
}

// PromServer is a Prometheus Server.
type promServer struct {
	address                string
	collector              prom.Collector
	enableProcessCollector bool
}

// newPromServer return a prometheus export server.
func newPromServer(opts *PromOptions) (*promServer, error) {
	if "" == opts.Address {
		return nil, errAddressInvalid
	}
	return &promServer{
		address:                opts.Address,
		collector:              opts.Collector,
		enableProcessCollector: !opts.disableProcessCollector,
	}, nil
}

// GoServe serves without blocking.
func (ps *promServer) goServe() {
	if ps.enableProcessCollector {
		prom.MustRegister(processCollector)
	}
	prom.MustRegister(ps.collector)
	http.Handle(route, promhttp.Handler())
	go func() {
		err := http.ListenAndServe(ps.address, nil)
		gpss.Glogger.Errorf("prometheus server listen failed: %v", err)
	}()
}
