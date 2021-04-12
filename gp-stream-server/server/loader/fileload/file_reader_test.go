package fileload

import (
	"context"
	"io/ioutil"
	"testing"

	"github.com/golang/mock/gomock"
	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	mock "github.com/pivotal/gp-stream-server/mocks"
	"github.com/pivotal/gp-stream-server/server/format"
	"github.com/pivotal/gp-stream-server/services"
	"github.com/stretchr/testify/assert"
)

func TestFileReader(t *testing.T) {
	l, _ := services.NewLogger(&services.LoggerOption{ProgramName: gpss.ProgramNameGpkafkaE2e, Dir: "./"})
	gpss.InitGlobalLogger(l)
	ctrl := gomock.NewController(t)
	pf := mock.NewMockPutFlow(ctrl)

	filename := "/tmp/gen.dat"
	err := ioutil.WriteFile(filename, []byte("test"), 0644)
	assert.NoError(t, err)

	cf, err := shared.NewCustomFormat(nil, "test", `a="1"`)
	assert.NoError(t, err)
	mfc, err := format.NewMultiFormatContainerFromSingleSource(nil, cf)
	assert.NoError(t, err)

	fr := NewFileReader("id", []string{filename}, mfc, pf, false)
	ctx := context.Background()
	c := make(chan struct{})
	pf.EXPECT().Put(gomock.Any(), gomock.Any()).Do(func(args ...interface{}) {
		close(c)
	}).Return(int64(1))
	pf.EXPECT().Close()
	fr.Start(ctx)
	<-c
	fr.Close()
}
