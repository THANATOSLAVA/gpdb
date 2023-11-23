package common

import (
	"bytes"
	"context"
	"io"
	"sync"

	"github.com/pivotal/gp-stream-server/server/engine/executor"
	"github.com/pivotal/gp-stream-server/services"
	"github.com/pivotal/gp-stream-server/utils/codec/csv"
	"github.com/pivotal/gp-stream-server/utils/db"
	"github.com/pivotal/gp-stream-server/utils/flow"
)

var _ SourceReader = (*GPDBSourceReader)(nil)
var _ flow.PutFlow = (*GPDBSourceReader)(nil)

// GPDBSourceReader is a reader to read data from gpdb, decode the tuples received via gpfdist protocol,
// and then push tuples to its downstream
type GPDBSourceReader struct {
	services.JobLogger
	mu         sync.RWMutex
	closed     bool
	downstream flow.PutFlow
	conn       db.GPDBConnection
	executor   executor.Executor
	columns    []db.ColumnType
	err        error
}

func (reader *GPDBSourceReader) Err() error {
	reader.mu.RLock()
	defer reader.mu.RUnlock()
	return reader.err
}

func (reader *GPDBSourceReader) setErr(err error) {
	reader.mu.Lock()
	defer reader.mu.Unlock()
	reader.err = err
}

func (reader *GPDBSourceReader) Put(ctx context.Context, data flow.FlowData) int64 {
	reader.mu.RLock()
	defer reader.mu.RUnlock()
	if reader.closed {
		return -1
	}
	var tuples []Tuple
	for _, d := range data.GetData() {
		decoder := csv.NewReader(bytes.NewReader(d.Bytes()))
		for {
			record, err := decoder.Read()
			// eof is an expected error when reader reaches eof
			if err == io.EOF {
				break
			}
			// unexpected error, we should quit and report error to upstream
			if err != nil {
				reader.Errorf("unexpected error when decoding tuple in GPDBSourceReader,err:%v,body:%s", err, string(d.Bytes()))
				return -1
			}
			tuple := NewTuple()
			for j, col := range record {
				if col.Null {
					tuple.AddColumn(reader.columns[j].Name(), reader.columns[j].DatabaseTypeName(), nil)
				} else {
					tuple.AddColumn(reader.columns[j].Name(), reader.columns[j].DatabaseTypeName(), col.Value)
				}
			}
			tuples = append(tuples, tuple)
		}
	}
	return reader.downstream.Put(ctx, NewTupleFlowData(tuples))
}

func (reader *GPDBSourceReader) LinkDownstream(downstream flow.PutFlow) {
	reader.downstream = downstream
}

func (reader *GPDBSourceReader) Start(ctx context.Context) error {
	go func() {
		if _, err := reader.executor.Exec(reader.conn); err != nil {
			reader.Errorf("execute executor in GPDBSourceReader error,err:%v", err)
			reader.setErr(err)
		} else {
			reader.Infof("execute executor in GPDBSourceReader successfully")
		}
		reader.Close()
	}()
	go func() {
		<-ctx.Done()
		reader.Close()
	}()
	return nil
}

func (reader *GPDBSourceReader) Close() {
	reader.mu.Lock()
	defer reader.mu.Unlock()
	if reader.closed {
		reader.Infof("gpdb source reader of job has already closed")
		return
	}
	reader.Infof("close gpdb source reader")
	reader.closed = true
	reader.downstream.Close()
}

func (reader *GPDBSourceReader) Commit() error {
	panic("commit is not supported for GPDBSourceReader")
}

func NewGPDBSourceReader(conn db.GPDBConnection, executor executor.Executor, columns []db.ColumnType) *GPDBSourceReader {
	return &GPDBSourceReader{conn: conn, executor: executor, columns: columns}
}
