package services

import (
	"context"
	"sync"
	"testing"

	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/utils/util"
	"github.com/stretchr/testify/assert"
)

var (
	bgCtx               = context.Background()
	tReq                = gpss.NewJobCollectRequest(gpss.JobCollectTypeTotal)
	rReq                = gpss.NewJobCollectRequest(gpss.JobCollectTypeRunning)
	jobCollectLogger, _ = NewLogger(DisableRotate(&LoggerOption{ProgramName: gpss.ProgramNameJobCollectServiceTest}))
)

func TestNewJobCollector(t *testing.T) {
	cases := []struct {
		logger gpss.Logger
		want   error
	}{
		{nil, errJobCollectorLoggerIsNil},
		{jobCollectLogger, nil},
	}

	for i, c := range cases {
		_, got := NewJobCollector(&JobCollectorOptions{Logger: c.logger})
		if !util.ErrMessageEqual(c.want, got) {
			t.Errorf("case[%v] got: %v != want: %v", i, got, c.want)
		}
	}
}

func TestIncDec(t *testing.T) {
	cases := []struct {
		// total
		inc      int
		dec      int
		expected int

		// running
		incRun      int
		decRun      int
		expectedRun int
	}{
		{10, 4, 6, 9, 6, 3},
		{0, 0, 0, 1, 1, 0},
		{1, 1, 0, 100, 87, 13},
		{0, 0, 0, 0, 0, 0},
	}

	wg := sync.WaitGroup{}

	for i, c := range cases {
		wg.Add(2)
		jc, err := NewJobCollector(&JobCollectorOptions{Logger: jobCollectLogger})
		assert.NoError(t, err)

		// test Inc and check
		// test Dec and check
		go func() {
			defer wg.Done()
			incBatch(jc, tReq, c.inc)
			var gotInc = jc.getTotalInt()
			// wait for all inc request handled
			for gotInc != c.inc {
				t.Logf("case: %v, wait for all inc request to be handled, (%v/%v)", i, gotInc, c.inc)
				gotInc = jc.getTotalInt()
			}
			// check again
			gotInc = jc.getTotalInt()
			assert.Equal(t, c.inc, gotInc, "case: %v", i)

			decBatch(jc, tReq, c.dec)
			var got = jc.getTotalInt()
			// wait for all dec request handled
			for got != c.expected {
				t.Logf("case: %v, wait for all dec request to be handled, (%v/%v)", i, c.inc-got, c.dec)
				got = jc.getTotalInt()
			}
			// check again
			got = jc.getTotalInt()
			assert.Equal(t, c.expected, got, "case: %v", i)
		}()

		// test Dec and check
		// test Inc and check
		go func() {
			defer wg.Done()
			decBatch(jc, rReq, c.decRun)
			var gotDecRunning = jc.getRunningInt()
			// wait for all dec request handled
			for -gotDecRunning != c.decRun {
				t.Logf("case: %v, wait for all dec request to be handled, (%v/%v)", i, -gotDecRunning, c.decRun)
				gotDecRunning = jc.getRunningInt()
			}
			// check again
			gotDecRunning = jc.getRunningInt()
			assert.Equal(t, c.decRun, -gotDecRunning, "case: %v", i)

			incBatch(jc, rReq, c.incRun)
			var gotRunning = jc.getRunningInt()
			// wait for all inc request handled
			for gotRunning != c.expectedRun {
				t.Logf("case: %v, wait for all inc request to be handled, (%v/%v)", i, c.expectedRun-gotRunning, c.incRun)
				gotRunning = jc.getRunningInt()
			}
			// check again
			gotRunning = jc.getRunningInt()
			assert.Equal(t, c.expectedRun, gotRunning, "case: %v", i)
		}()
		wg.Wait()
	}
}

// just for tests
func (jc *JobCollector) getTotalInt() int {
	return int(jc.getTotal())
}

// just for tests
func (jc *JobCollector) getRunningInt() int {
	return int(jc.getRunning())
}

func incBatch(jc *JobCollector, req *gpss.JobCollectRequest, incNum int) {
	for i := 0; i < incNum; i++ {
		_ = jc.Inc(bgCtx, req)
	}
}

func decBatch(jc *JobCollector, req *gpss.JobCollectRequest, decNum int) {
	for i := 0; i < decNum; i++ {
		_ = jc.Dec(bgCtx, req)
	}
}

func TestPseudo(t *testing.T) {
	pseudo := NewPseudoJobCollector()
	var err error
	err = pseudo.Inc(bgCtx, tReq)
	assert.NoError(t, err)
	err = pseudo.Inc(bgCtx, rReq)
	assert.NoError(t, err)
	err = pseudo.Dec(bgCtx, tReq)
	assert.NoError(t, err)
	err = pseudo.Dec(bgCtx, rReq)
	assert.NoError(t, err)

}
