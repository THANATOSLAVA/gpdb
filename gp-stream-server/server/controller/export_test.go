package controller

// prom export
var (
	NewPromServer     = newPromServer
	ErrAddressInvalid = errAddressInvalid
	DisPC             = disableProcessCollector
	GetListenRoute    = func(opts *PromOptions) string { return opts.getListenRoute() }
)
