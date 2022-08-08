package fileload

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/ioutil"
	"os"
	"os/exec"
	"sync"

	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/server/format"
	"github.com/pivotal/gp-stream-server/utils/flow"
)

// FileReader reads data from local storage
type FileReader struct {
	id           string
	formatter    format.Container
	fpool        *format.FPool
	filenames    []string
	parallel     int
	stream       flow.PutFlow
	result       error
	useMeta      bool
	closeLock    sync.Mutex
	abort        context.CancelFunc
	closed       bool
	workdir      string
	isFile       bool
	cmd          *exec.Cmd
	stderrAsFail bool
}

// NewFileReader creates a FileReader instance.
// Context is used to interrupt the worker.
func NewFileReader(id string, filenames []string,
	formatter format.Container, stream flow.PutFlow,
	useMeta bool, workdir string, isFile bool) *FileReader {

	return &FileReader{
		id:        id,
		formatter: formatter,
		fpool:     format.NewFPool(),
		filenames: filenames,
		stream:    stream,
		parallel:  1,
		useMeta:   useMeta,
		closed:    false,
		workdir:   workdir,
		isFile:    isFile,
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

func (fr *FileReader) ioworkerDefault(ctx context.Context, rd io.Reader, filename string) error {
	data, err := ioutil.ReadAll(rd)
	if err != nil {
		return err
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
		return err
	}

	flowData := &flow.DefaultFlowData{
		Data: []*format.FData{
			fdata,
		},
	}

	r := fr.stream.Put(ctx, flowData)
	if r <= 0 {
		return errors.New("put to flow channel fail")
	}
	return nil
}

// ioworkerChunk read csv/delimited data and split it into blocks
// and then put blocks into fr.stream
// return true if there is no error,
// error will be stored in fr.result and return false
func (fr *FileReader) ioworkerChunk(ctx context.Context, rd io.Reader, filename string) error {
	var (
		bs        = BlockSize
		dataBegin int
		dataEnd   int
		quote     byte
		escape    byte
		header    bool
		newline   string
		eol       []byte
		err       error
		fmtTyp    formatType
	)
	formatname := fr.formatter.GetFormat()

	r := bufio.NewReader(rd)
	block := make([]byte, bs)

	if formatname == "CSV" {
		quote, escape, newline, header, err = fr.getCsvOptions()
	} else if formatname == "CUSTOM" {
		quote, escape, eol, fmtTyp, err = fr.getDeliOptions()
	} else {
		return fmt.Errorf("format %s of file %s is not supported", formatname, filename)

	}
	if err != nil {
		return err
	}

	if formatname == "CUSTOM" && quote != 0 {
		newline = string(eol)
	}

	gpss.Glogger.Debugf("reading file: %s and send it it to GP in chunk size %d", filename, bs)

	for {
		n, err := r.Read(block[dataBegin:])
		currentSize := n + dataBegin
		if err != nil && err != io.EOF {
			return err
		}
		if currentSize == 0 { // end of file and no data in block
			break
		}

		if formatname == "CSV" || (formatname == "CUSTOM" && quote != 0) {
			dataEnd = getDataBlockCSV(block[:currentSize], bs, quote, escape, newline, header)
		} else if formatname == "CUSTOM" {
			// only not quoted multi-byte delimited format will go here
			dataEnd = getDataBlockDeli(block[:currentSize], bs, eol, escape, fmtTyp)
		} else {
			return fmt.Errorf("format %s of file %s is not supported", formatname, filename)
		}

		if dataEnd < 0 {
			return fmt.Errorf("data block is too small for a complete line. Please set a larger block size, current block size: %d",
				bs)
		}

		if header {
			header = false
			copy(block[:currentSize-dataEnd], block[dataEnd:currentSize])
			dataBegin = currentSize - dataEnd
			continue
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
			return err
		}

		flowData := &flow.DefaultFlowData{
			Data: []*format.FData{
				fdata,
			},
		}
		r := fr.stream.Put(ctx, flowData)
		if r <= 0 {
			return errors.New("put to flow channel fail")
		}

		copy(block[:currentSize-dataEnd], block[dataEnd:currentSize])
		dataBegin = currentSize - dataEnd

	}
	return nil
}

func (fr *FileReader) startFreader(filename string) (freader io.ReadCloser, stderr io.ReadCloser, err error) {
	if fr.isFile {
		// for input source file
		freader, err = os.Open(filename)
	} else {
		fr.cmd = exec.Command("bash", "-c", filename)
		fr.cmd.Dir = fr.workdir
		freader, err = fr.cmd.StdoutPipe()
		if err != nil {
			return
		}
		stderr, err = fr.cmd.StderrPipe()
		if err != nil {
			return
		}
		err = fr.cmd.Start()
		if err != nil {
			return
		}
	}
	return
}

func (fr *FileReader) closeFreader(freader io.ReadCloser, stderr io.ReadCloser) (err error) {

	var cmderr []byte
	if fr.isFile {
		if err = freader.Close(); err != nil {
			return err
		}
		// read error from cmd stderr
	} else {
		cmderr, err = io.ReadAll(stderr)
		if err != nil {
			return err
		}
		if len(cmderr) != 0 {
			if fr.stderrAsFail {
				return errors.New(string(cmderr))
			} else {
				gpss.Glogger.Warnf("stderr from cmd '%s': %s", fr.cmd.String(), string(cmderr))
			}
		}

		// if the input source is exec, we call Wait() to close the stdout and stderr pipe
		// Wait() must be called after the command is done, and read from pipes is finished
		if err := fr.cmd.Wait(); err != nil {
			return err
		}
	}
	return nil
}

func (fr *FileReader) worker(ctx context.Context) {
	defer func() {
		fr.Close()
	}()
	for _, filename := range fr.filenames {

		freader, stderr, err := fr.startFreader(filename)
		if err != nil {
			fr.result = err
			gpss.Glogger.Warnf("open or execute '%s' failed: %v", filename, fr.result)
			break
		}

		format := fr.formatter.GetFormat()
		customFormat := fr.formatter.GetFormatFunction()
		if format == "CSV" || (format == "CUSTOM" && customFormat == "delimited_in") {
			err = fr.ioworkerChunk(ctx, freader, filename)
			if err != nil {
				if fr.result == nil {
					fr.result = err
				}
				gpss.Glogger.Warnf("ioworkerChunk for file '%s' failed or aborted: %v", filename, fr.result)
			}
		} else {
			err = fr.ioworkerDefault(ctx, freader, filename)
			if err != nil {
				if fr.result == nil {
					fr.result = err
				}
				gpss.Glogger.Warnf("ioworkerDefault for file '%s' failed or aborted: %v", filename, fr.result)
			}
		}

		if err = fr.closeFreader(freader, stderr); err != nil {
			fr.result = err
			gpss.Glogger.Warnf("close '%s' failed: %v", filename, fr.result)
		}

		if fr.result != nil {
			// we have some error during reading
			break
		}
	}

	gpss.Glogger.Debugf("Reader %v finished", fr.id)
}
