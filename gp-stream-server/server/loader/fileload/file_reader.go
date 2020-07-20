package fileload

import (
	"bytes"
	"context"
	"fmt"
	"io/ioutil"
	"sync"

	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/server/format"
	"github.com/pivotal/gp-stream-server/utils/flow"
)

// FileReader reads data from local storage
type FileReader struct {
	id        string
	formatter format.Container
	fpool     *format.FPool
	filenames []string
	parallel  int
	stream    flow.PutFlow
	result    error
	useMeta   bool

	closeLock sync.Mutex
	abort     context.CancelFunc
}

// NewFileReader creates a FileReader instance.
// Context is used to interrupt the worker.
func NewFileReader(id string, filenames []string,
	formatter format.Container, stream flow.PutFlow,
	useMeta bool) *FileReader {

	return &FileReader{
		id:        id,
		formatter: formatter,
		fpool:     format.NewFPool(),
		filenames: filenames,
		stream:    stream,
		parallel:  1,
		useMeta:   useMeta,
	}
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

	gpss.Glogger.Debugf("Reader %v closed", fr.id)
	if fr.abort != nil {
		fr.abort()
	}
	if fr.stream != nil {
		fr.stream.Close()
		fr.stream = nil
	}
}

func (fr *FileReader) ioworker(ctx context.Context, filename string) bool {
	data, err := ioutil.ReadFile(filename)
	if err != nil {
		fr.result = err
		return false
	}

	gpss.Glogger.Debugf("Reader %v read %v bytes from %s", fr.id, len(data), filename)
	var metadata []byte
	// Avoid generation of metadata if not necessary
	if fr.useMeta {
		buf := bytes.Buffer{}
		fmt.Fprintf(&buf, `{"filename": "%s"}`, filename)
		metadata = buf.Bytes()
	}

	fdata, err := fr.formatter.FormatData(fr.fpool, nil, data, metadata)
	if err != nil {
		fr.result = err
		return false
	}

	flowData := &flow.DefaultFlowData{
		Data: []*format.FData{
			fdata,
		},
	}

	fr.closeLock.Lock()
	defer fr.closeLock.Unlock()
	if fr.stream == nil {
		return false
	}
	r := fr.stream.Put(flowData, ctx)
	return r > 0
}

func (fr *FileReader) worker(ctx context.Context) {
	defer func() {
		fr.Close()
	}()

	for _, filename := range fr.filenames {
		if !fr.ioworker(ctx, filename) {
			gpss.Glogger.Warnf("ioworker for file %s failed", filename)
			break
		}
	}

	gpss.Glogger.Debugf("Reader %v finished", fr.id)
}
