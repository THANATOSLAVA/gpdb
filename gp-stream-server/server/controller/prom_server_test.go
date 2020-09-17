package controller_test

import (
	"io/ioutil"
	"net/http"
	"runtime"
	"testing"
	"time"

	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/server/controller"
	"github.com/pivotal/gp-stream-server/services"
	"github.com/pivotal/gp-stream-server/utils/util"
	"github.com/stretchr/testify/assert"
)

// This package controller_test is only end2end test for prome server
// so services can used directly here.
// If new tests are unit tests, then it should use the interface in gpss instead of services.

func TestNewPromServer(t *testing.T) {
	cases := []struct {
		addr string
		want error
	}{
		{"", controller.ErrAddressInvalid},
		{":5001", nil},
	}
	for i, c := range cases {
		opts := &controller.PromOptions{Address: c.addr}
		_, got := controller.NewPromServer(opts)
		if !util.ErrMessageEqual(got, c.want) {
			t.Errorf("got: %v != want: %v, in case[%v]\n", got, c.want, i)
		}
	}
}

// logger for prome server test
var promLogger, _ = services.NewLogger(&services.LoggerOption{ProgramName: gpss.ProgramNameJobCollectServiceTest})

func TestRunPrometheusServer(t *testing.T) {
	cases := []struct {
		addr string
		want error
	}{
		{"127.0.0.1:5001", nil},
	}
	for i, c := range cases {
		collector, _ := services.NewJobCollector(&services.JobCollectorOptions{Logger: promLogger})
		opts := &controller.PromOptions{Address: c.addr, Collector: collector}
		if runtime.GOOS == "darwin" {
			controller.DisPC(opts)
		}
		got := controller.RunPrometheusServer(opts)
		if !util.ErrMessageEqual(got, c.want) {
			t.Errorf("got: %v != want: %v, in case[%v]\n", got, c.want, i)
		}
		if nil != got {
			continue
		}
		time.Sleep(3 * time.Second) // wait for prometheus server start
		rep, err := http.Get(controller.GetListenRoute(opts))
		assert.NoError(t, err)
		assert.Equal(t, rep.StatusCode, http.StatusOK)
		b, _ := ioutil.ReadAll(rep.Body)
		rep.Body.Close()
		bstring := string(b)
		assert.Contains(t, bstring, services.MetricNameTotalJobs)
		assert.Contains(t, bstring, services.MetricNameRunningJobs)
	}
}

func init() {
	l, _ := services.NewLogger(&services.LoggerOption{ProgramName: gpss.ProgramNameGpssTest, Dir: "./"})
	gpss.InitGlobalLogger(l)
}
