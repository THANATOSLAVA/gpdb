package fileunload

import (
	"bufio"
	"context"
	"github.com/pivotal/gp-stream-server/server/loader/common"
	"os"
)

var _ common.TargetWriter = (*FileTargetWriter)(nil)

type FileTargetWriter struct {
	common.BaseTargetWriter
	path           string
	file           *os.File
	bufferedWriter *bufio.Writer
}

func (writer *FileTargetWriter) Write(ctx context.Context) error {
	panic("unsupported operation")
}

func (writer *FileTargetWriter) Init() (err error) {
	if writer.file, err = os.OpenFile(writer.path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644); err != nil {
		writer.Errorf("error open file:%s, err:%v", writer.path, err)
		return err
	}
	writer.Infof("open file:%v success", writer.path)
	writer.bufferedWriter = bufio.NewWriter(writer.file)
	return
}

func (writer *FileTargetWriter) WriteTuple(tuple common.Tuple) error {
	bs, err := writer.GetTupleFormatter().FormatTuple(tuple)
	if err != nil {
		return err
	}
	if _, err = writer.bufferedWriter.Write(bs); err != nil {
		return err
	}
	return nil
}

func (writer *FileTargetWriter) WriteTuples(tuples []common.Tuple) error {
	for _, tuple := range tuples {
		if err := writer.WriteTuple(tuple); err != nil {
			return err
		}
	}
	return nil
}

func (writer *FileTargetWriter) Commit() error {
	if err := writer.bufferedWriter.Flush(); err != nil {
		writer.Errorf("error flush buffer writer, file:%s, err:%v", writer.path, err)
		return err
	}
	if err := writer.file.Sync(); err != nil {
		writer.Errorf("error commit file:%s, err:%v", writer.path, err)
		return err
	}
	return nil
}

func (writer *FileTargetWriter) Rollback() error {
	// Rollback is not supported by FileTargetWriter, we shouldn't raise any error
	return nil
}

func (writer *FileTargetWriter) Close() error {
	if writer.file != nil {
		writer.Infof("close file:%s", writer.path)
		if err := writer.file.Close(); err != nil {
			writer.Errorf("error close file:%s, err:%v", writer.path, err)
			return err
		}
	}
	return nil
}

func NewFileWriter(path string) *FileTargetWriter {
	return &FileTargetWriter{path: path}
}
