package controller

import (
	"github.com/prometheus/client_golang/prometheus/collectors"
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
	httpPrefix = "http://"
	route      = "/metrics" // prometheus default route
)

// errors
var (
	errAddressInvalid = errors.New("listen address is invalid")
)

// processCollector is a collector for gpss process
var processCollector = collectors.NewProcessCollector(collectors.ProcessCollectorOpts{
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

func (opts *PromOptions) getListenRoute() string {
	return httpPrefix + opts.Address + route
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
	err = server.goServe()
	if nil == err {
		gpss.Glogger.Infof("gpss serves on %v for Prometheus", opts.getListenRoute())
	}
	return
}

// PromServer is a Prometheus Server.
type promServer struct {
	address                string
	collector              prom.Collector
	enableProcessCollector bool
	registry               *prom.Registry // register custom collector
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
		registry:               prom.NewRegistry(),
	}, nil
}

// GoServe serves without blocking.
func (ps *promServer) goServe() (err error) {
	if err = ps.registerProcess(); nil != err {
		return
	}
	if err = ps.registerCollector(); nil != err {
		return
	}
	handler := promhttp.InstrumentMetricHandler(ps.registry, promhttp.HandlerFor(ps.registry, promhttp.HandlerOpts{}))
	http.Handle(route, handler)
	go func() {
		err := http.ListenAndServe(ps.address, nil)
		gpss.Glogger.Errorf("prometheus server listen failed: %v", err)
	}()
	return
}

func (ps *promServer) registerProcess() (err error) {
	if !ps.enableProcessCollector {
		return
	}
	err = ps.registry.Register(processCollector)
	return
}

func (ps *promServer) registerCollector() (err error) {
	return ps.registry.Register(ps.collector)
}
