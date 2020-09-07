package controller

import (
	"context"

	gpss "github.com/pivotal/gp-stream-server"
)

var collectorCtx = context.Background()

// collector is a super set of JobCollectService
// some methods are added to be used easily.
type collector struct {
	jc   gpss.JobCollectService
	tReq *gpss.JobCollectRequest // total request
	rReq *gpss.JobCollectRequest // running request
}

func newCollector(jc gpss.JobCollectService) (*collector, error) {
	return &collector{
		jc:   jc,
		tReq: gpss.NewJobCollectRequest(gpss.JobCollectTypeTotal),
		rReq: gpss.NewJobCollectRequest(gpss.JobCollectTypeRunning),
	}, nil
}

func (c *collector) inc() error {
	return c.jc.Inc(collectorCtx, c.tReq)
}

func (c *collector) dec() error {
	return c.jc.Dec(collectorCtx, c.tReq)
}

func (c *collector) incRunning() error {
	return c.jc.Inc(collectorCtx, c.rReq)
}

func (c *collector) decRunning() error {
	return c.jc.Dec(collectorCtx, c.rReq)
}
