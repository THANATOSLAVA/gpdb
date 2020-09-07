package controller

import (
	"testing"

	gomock "github.com/golang/mock/gomock"
	mock "github.com/pivotal/gp-stream-server/tests"
	"github.com/pkg/errors"
	"github.com/stretchr/testify/assert"
)

func TestCollector(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()
	var err error
	mockjc := mock.NewMockJobCollectService(ctrl)
	c, err := newCollector(mockjc)
	assert.NoError(t, err)

	var errInc = errors.New("errInc")
	var errDec = errors.New("errDec")
	var errIncRunning = errors.New("errIncRunning")
	var errDecRunning = errors.New("errDecRunning")
	mockjc.EXPECT().Inc(collectorCtx, c.tReq).Return(errInc)
	mockjc.EXPECT().Dec(collectorCtx, c.tReq).Return(errDec)
	mockjc.EXPECT().Inc(collectorCtx, c.rReq).Return(errIncRunning)
	mockjc.EXPECT().Dec(collectorCtx, c.rReq).Return(errDecRunning)

	err = c.inc()
	assert.Equal(t, err, errInc)
	err = c.dec()
	assert.Equal(t, err, errDec)
	err = c.incRunning()
	assert.Equal(t, err, errIncRunning)
	err = c.decRunning()
	assert.Equal(t, err, errDecRunning)
}
