package services

import (
	"context"
	"errors"

	gpss "github.com/pivotal/gp-stream-server"
	prom "github.com/prometheus/client_golang/prometheus"
)

// metrics:
// 		gpss_jobs_total
// 		gpss_jobs_running
// 		gpss_process_cpu_seconds_total
// 		gpss_process_open_fds
// 		gpss_process_max_fds
// 		gpss_process_virtual_memory_bytes
// 		gpss_process_virtual_memory_max_bytes
// 		gpss_process_resident_memory_bytes
// 		gpss_process_start_time_seconds

// prometheus msg
const (
	helpMsgTotalJob   = "Current total number of jobs in gpss"
	helpMsgRunningJob = "Current number of running jobs in gpss"
	msgMetricFailed   = "new metric failed: %v"
)

// gpss metric names
var (
	MetricNameTotalJobs   = prom.BuildFQName(gpss.ProgramNameGpss, "", string(gpss.JobCollectTypeTotal))
	MetricNameRunningJobs = prom.BuildFQName(gpss.ProgramNameGpss, "", string(gpss.JobCollectTypeRunning))
)

// errors
var (
	errJobCollectorLoggerIsNil = errors.New(" job collector logger is nil")
)

// JobCollector is an implementation of JobCollectService.
type JobCollector struct {
	// logger
	logger gpss.Logger

	// total and running jobs number
	total   int64
	running int64

	// used for prometheus
	t *prom.Desc
	r *prom.Desc

	// internal use
	chanMap map[gpss.JobCollectType]chan *request // used to find chan quickly
	tchan   chan *request                         // job total chan
	rchan   chan *request                         // job running chan
}

// JobCollectorOptions is the options for JobCollector
type JobCollectorOptions struct {
	Logger gpss.Logger
}

// NewJobCollector returns a JobCollector instance.
func NewJobCollector(options *JobCollectorOptions) (*JobCollector, error) {
	if nil == options.Logger {
		return nil, errJobCollectorLoggerIsNil
	}
	c := &JobCollector{
		logger: options.Logger,
		t: prom.NewDesc(
			MetricNameTotalJobs,
			helpMsgTotalJob,
			nil, nil,
		),
		r: prom.NewDesc(
			MetricNameRunningJobs,
			helpMsgRunningJob,
			nil, nil,
		),
	}
	c.init()
	c.goServe()
	return c, nil
}

// Inc implements JobCollectService.Inc
func (jc *JobCollector) Inc(ctx context.Context, req *gpss.JobCollectRequest) (err error) {
	ch, err := jc.getChanByRequest(req)
	if nil != err {
		return
	}
	jc.add(ch, 1)
	return
}

// Dec implements JobCollectService.Dec
func (jc *JobCollector) Dec(ctx context.Context, req *gpss.JobCollectRequest) (err error) {
	ch, err := jc.getChanByRequest(req)
	if nil != err {
		return
	}
	jc.add(ch, -1)
	return
}

// init internal used chan stuff
func (jc *JobCollector) init() {
	jc.tchan = make(chan *request)
	jc.rchan = make(chan *request)
	jc.chanMap = map[gpss.JobCollectType]chan *request{
		gpss.JobCollectTypeTotal:   jc.tchan,
		gpss.JobCollectTypeRunning: jc.rchan,
	}
}

func (jc *JobCollector) getChanByRequest(req *gpss.JobCollectRequest) (got chan *request, err error) {
	got, ok := jc.chanMap[req.GetJobCollectType()]
	if !ok {
		err = gpss.ErrorUnknownJobCollectType
	}
	return
}

func (jc *JobCollector) add(ch chan *request, i int64) {
	go func() {
		r := newWriteRequest(i)
		ch <- r
	}()
}

func (jc *JobCollector) getTotal() int64 {
	r := newReadRequest()
	go func() {
		jc.tchan <- r
	}()
	return <-r.ready
}

func (jc *JobCollector) getRunning() int64 {
	r := newReadRequest()
	go func() {
		jc.rchan <- r
	}()
	return <-r.ready
}

func (jc *JobCollector) goServe() {
	jc.goServeTotal()
	jc.goServeRunning()
}

func (jc *JobCollector) goServeTotal() {
	go func() {
		for r := range jc.tchan {
			if r.isRead() {
				r.ready <- jc.total
			} else {
				jc.total += r.val
			}
		}
	}()
}

func (jc *JobCollector) goServeRunning() {
	go func() {
		for r := range jc.rchan {
			if r.isRead() {
				r.ready <- jc.running
			} else {
				jc.running += r.val
			}
		}
	}()
}

// Describe implements prometheus method.
func (jc *JobCollector) Describe(ch chan<- *prom.Desc) {
	ch <- jc.t
	ch <- jc.r
}

// Collect implements prometheus method.
func (jc *JobCollector) Collect(ch chan<- prom.Metric) {
	r := jc.getRunning()
	t := jc.getTotal()
	jc.fillMetric(ch, jc.t, t)
	jc.fillMetric(ch, jc.r, r)
}

func (jc *JobCollector) fillMetric(ch chan<- prom.Metric, des *prom.Desc, val int64) {
	metric, err := prom.NewConstMetric(des, prom.GaugeValue, float64(val))
	if nil != err {
		jc.logger.Errorf(msgMetricFailed, err)
		return
	}
	ch <- metric
}

const (
	typeRead = iota
	typeWrite
)

type request struct {
	typ   int
	val   int64
	ready chan int64
}

func newReadRequest() *request {
	return &request{typ: typeRead, ready: make(chan int64, 1)}
}

func newWriteRequest(val int64) *request {
	return &request{typ: typeWrite, val: val}
}

func (r *request) isRead() bool {
	return r.typ == typeRead
}

// NewPseudoJobCollector returns a pseudo job collector.
func NewPseudoJobCollector() *PseudoJobCollector {
	return &PseudoJobCollector{}
}

// PseudoJobCollector is an pseudo job collector
// and is used for uniform code style or tests.
type PseudoJobCollector struct{}

// Inc does nothing
func (pjc *PseudoJobCollector) Inc(ctx context.Context, req *gpss.JobCollectRequest) (err error) {
	return nil
}

// Dec does nothing
func (pjc *PseudoJobCollector) Dec(ctx context.Context, req *gpss.JobCollectRequest) (err error) {
	return nil
}
