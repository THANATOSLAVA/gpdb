package fileload

import (
	"context"
	"io/ioutil"
	"sync"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/pivotal/gp-stream-server/common/jobconfig/fileconfig"
	"github.com/pivotal/gp-stream-server/kafkaload/format"
	"github.com/pivotal/gp-stream-server/utils/flow"
)

// FileReader reads data from local storage
type FileReader struct {
	id        string
	formatter format.Format
	filename  string
	stream    flow.PutFlow
	result    error

	closeLock sync.Mutex
	abort     context.CancelFunc
}

// NewFileReader creates a FileReader instance.
// Context is used to interrupt the worker.
func NewFileReader(id string, config *fileconfig.Config,
	formatter format.Format, stream flow.PutFlow) (*FileReader, error) {
	filepath := config.File.Source.GetFilePath()

	return &FileReader{
		id:        id,
		formatter: formatter,
		filename:  filepath,
		stream:    stream,
	}, nil
}

// Start starts reading file data
func (fr *FileReader) Start() {
	ctx, abort := context.WithCancel(context.Background())
	fr.abort = abort
	go fr.worker(ctx)
}

// Close closes output flow. Should cancel context before Close.
func (fr *FileReader) Close() {
	fr.closeLock.Lock()
	defer fr.closeLock.Unlock()
	if fr.abort != nil {
		fr.abort()
	}

}

func (fr *FileReader) worker(ctx context.Context) {
	defer func() {
		fr.stream.Close()
		fr.stream = nil
	}()

	data, err := ioutil.ReadFile(fr.filename)
	if err != nil {
		fr.result = err
		return
	}
	gplog.Debug("Reader %v read %v bytes from %s", fr.id, len(data), fr.filename)
	fpool := format.NewFPool()
	fdata, err := fr.formatter.FormatData(fpool, nil, data)
	if err != nil {
		fr.result = err
		return
	}

	flowData := &flow.DefaultFlowData{
		Data: []*format.FData{
			fdata,
		},
	}
	fr.stream.Put(flowData, ctx)

	gplog.Debug("Reader %v finished", fr.id)
}
