package fileload

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"io/ioutil"
	"os"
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
	closed    bool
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
		closed:    false,
	}
}

// Start starts reading file data
func (fr *FileReader) Start(ctx context.Context) {
	ctxWorker, abort := context.WithCancel(ctx)
	fr.abort = abort
	go fr.worker(ctxWorker)
}

// Close closes output flow. Should cancel context before Close.
func (fr *FileReader) Close() {
	fr.closeLock.Lock()
	defer fr.closeLock.Unlock()
	if fr.closed {
		return
	}
	if fr.abort != nil {
		fr.abort()
	}
	fr.closed = true
	gpss.Glogger.Debugf("Reader %v closed", fr.id)
	fr.stream.Close()
}

func (fr *FileReader) ioworkerDefault(ctx context.Context, filename string) bool {
	data, err := ioutil.ReadFile(filename)
	if err != nil {
		fr.result = err
		return false
	}

	gpss.Glogger.Debugf("Reader %v read %v bytes from %s", fr.id, len(data), filename)
	var metadata []byte

	if fr.useMeta {
		buf := bytes.Buffer{}
		fmt.Fprintf(&buf, `{"filename": "%s"}`, filename)
		metadata = buf.Bytes()
	}

	fdata, err := fr.formatter.FormatData(fr.fpool, nil, data, metadata, string(metadata))
	if err != nil {
		fr.result = err
		return false
	}

	flowData := &flow.DefaultFlowData{
		Data: []*format.FData{
			fdata,
		},
	}

	r := fr.stream.Put(ctx, flowData)
	return r > 0
}

// ioworkerChunk read csv/delimited data and split it into blocks
// and then put blocks into fr.stream
// return true if there is no error,
// error will be stored in fr.result and return false
func (fr *FileReader) ioworkerChunk(ctx context.Context, filename string) bool {
	var (
		bs        = BlockSize
		isCRLF    = false
		dataBegin int
		dataEnd   int
		quote     byte
		escape    byte
		newline   byte
		header    bool
		quoteEol  []byte
		eol       []byte
	)
	formatname := fr.formatter.GetFormat()

	freader, err := os.Open(filename)
	if err != nil {
		fr.result = err
		return false
	}
	defer freader.Close()
	r := bufio.NewReader(freader)
	block := make([]byte, bs)

	if formatname == "CSV" {
		quote, escape, newline, isCRLF, header, err = fr.getCsvOptions()
	} else if formatname == "CUSTOM" {
		quote, escape, eol, err = fr.getDeliOptions()
	} else {
		fr.result = fmt.Errorf("format %s of file %s is not supported", formatname, filename)
		return false
	}
	if err != nil {
		fr.result = err
		return false
	}

	if formatname == "CUSTOM" {
		if quote != 0 {
			quoteEol = append(quoteEol, quote)
		}
		quoteEol = append(quoteEol, eol...)
	}

	gpss.Glogger.Debugf("reading file: %s and send it it to GP in chunk size %d", filename, bs)

	for {
		n, err := r.Read(block[dataBegin:])
		currentSize := n + dataBegin
		if err != nil && err != io.EOF {
			fr.result = err
			return false
		}
		if currentSize == 0 { // end of file and no data in block
			break
		}

		if formatname == "CSV" {
			dataEnd = getDataBlockCSV(block[:currentSize], bs, quote, escape, newline, isCRLF, header)
			if header {
				header = false
				copy(block[:currentSize-dataEnd], block[dataEnd:currentSize])
				dataBegin = currentSize - dataEnd
				continue
			}
		} else {
			dataEnd = getDataBlockDeli(block[:currentSize], bs, quoteEol, escape)
		}

		if dataEnd < 0 {
			fr.result = fmt.Errorf("data block is too small for a complete line. Please set a larger block size, current block size: %d",
				bs)
			return false
		}
		var metadata []byte

		if fr.useMeta {
			buf := bytes.Buffer{}
			fmt.Fprintf(&buf, `{"filename": "%s"}`, filename)
			metadata = buf.Bytes()
		}
		fdata, err := fr.formatter.FormatData(fr.fpool, nil, block[:dataEnd], metadata, string(metadata))
		gpss.Glogger.Debugf("get data chunk length: %d", dataEnd)
		if err != nil {
			fr.result = err
			return false
		}

		flowData := &flow.DefaultFlowData{
			Data: []*format.FData{
				fdata,
			},
		}
		r := fr.stream.Put(ctx, flowData)
		if r <= 0 {
			return false
		}

		copy(block[:currentSize-dataEnd], block[dataEnd:currentSize])
		dataBegin = currentSize - dataEnd

	}
	return true
}

func (fr *FileReader) worker(ctx context.Context) {
	defer func() {
		fr.Close()
	}()
	for _, filename := range fr.filenames {
		format := fr.formatter.GetFormat()
		customFormat := fr.formatter.GetFormatFunction()
		if format == "CSV" || (format == "CUSTOM" && customFormat == "delimited_in") {
			if !fr.ioworkerChunk(ctx, filename) {
				gpss.Glogger.Warnf("ioworker for file %s failed or aborted: %v", filename, fr.result)
				break
			}
		} else {
			if !fr.ioworkerDefault(ctx, filename) {
				gpss.Glogger.Warnf("ioworkerDefault for file %s failed or aborted: %v", filename, fr.result)
				break
			}
		}

	}

	gpss.Glogger.Debugf("Reader %v finished", fr.id)
}
