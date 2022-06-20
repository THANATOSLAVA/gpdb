package fileload

import (
	"context"
	"io"
	"io/ioutil"
	"testing"

	"github.com/golang/mock/gomock"
	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	mock "github.com/pivotal/gp-stream-server/mocks"
	"github.com/pivotal/gp-stream-server/server/format"
	"github.com/pivotal/gp-stream-server/services"
	"github.com/pivotal/gp-stream-server/utils/flow"
	"github.com/stretchr/testify/assert"
)

func TestFileReader(t *testing.T) {
	l, _ := services.NewLogger(&services.LoggerOption{ProgramName: gpss.ProgramNameGpkafkaE2e, Dir: "./"})
	gpss.InitGlobalLogger(l)
	ctrl := gomock.NewController(t)
	pf := mock.NewMockPutFlow(ctrl)

	fr := newFileReader(t, pf, true)
	ctx := context.Background()
	c := make(chan struct{})
	pf.EXPECT().Put(gomock.Any(), gomock.Any()).Do(func(args ...interface{}) {
		close(c)
	}).Return(int64(1))
	pf.EXPECT().Close()
	fr.Start(ctx)
	<-c
	fr.Close()
	assert.NoError(t, fr.result)
}

func TestStartCloseFreader(t *testing.T) {
	cases := []struct {
		isFile   bool
		filename string
		out      string
	}{
		{false, "echo \"a\nb,c'd', \\\"e\"", "a\nb,c'd', \"e\n"},
		{true, "/tmp/data.csv", "test"},
	}

	l, _ := services.NewLogger(&services.LoggerOption{ProgramName: gpss.ProgramNameGpkafkaE2e, Dir: "./"})
	gpss.InitGlobalLogger(l)
	ctrl := gomock.NewController(t)
	pf := mock.NewMockPutFlow(ctrl)
	fr := newFileReader(t, pf, false)
	filename := "/tmp/data.csv"
	err := ioutil.WriteFile(filename, []byte("test"), 0644)
	assert.NoError(t, err)

	for _, c := range cases {
		fr.isFile = c.isFile
		freader, stderr, err := fr.startFreader(c.filename)
		assert.NoError(t, err)
		read, err := io.ReadAll(freader)
		assert.NoError(t, err)
		assert.Equal(t, string(read), c.out)
		if !c.isFile {
			out, err := io.ReadAll(stderr)
			assert.NoError(t, err)
			assert.Empty(t, out)
		}
		err = fr.closeFreader(freader, stderr)
		assert.NoError(t, err)
	}
}

func newFileReader(t *testing.T, pf flow.PutFlow, isFile bool) *FileReader {
	filename := "/tmp/gen.dat"
	err := ioutil.WriteFile(filename, []byte("test"), 0644)
	assert.NoError(t, err)

	cf, err := shared.NewCustomFormat(nil, "test", `a="1"`)
	assert.NoError(t, err)
	mfc, err := format.NewMultiFormatContainerFromSingleSource(nil, cf)
	assert.NoError(t, err)
	return NewFileReader("id", []string{filename}, mfc, pf, false, "", isFile)
}
