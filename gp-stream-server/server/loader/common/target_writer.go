package common

import (
	"context"
	"github.com/pivotal/gp-stream-server/services"
	"github.com/pivotal/gp-stream-server/utils/flow"
	"sync"
)

var _ TargetWriter = (*MultiTargetWriter)(nil)

// TargetWriter reads data from upstream and write data to target, which would be:
// 1.regular file
// 2.kafka
// 3.rabbitmq queue/stream
type TargetWriter interface {

	// LinkUpstream links upstream with TargetWriter,
	LinkUpstream(upstream flow.GetFlow)

	// Init inits the target writer
	Init() error

	// Write continuously pull data from upstream and write to target until upstream is drained
	Write(ctx context.Context) error

	// WriteTuple writes one tuple to target
	WriteTuple(tuple Tuple) error

	// WriteTuples writes multi tuples to target
	WriteTuples(tuple []Tuple) error

	// Commit commits the previous write to target
	Commit() error

	// Rollback rollbacks the previous write to target
	Rollback() error

	// Close closes the writer
	// This method should be idempotent and can be called multi times safely
	Close() error
}

type BaseTargetWriter struct {
	services.JobLogger
	mu             sync.Mutex
	upstream       flow.GetFlow
	tupleFormatter TupleFormatter
}

func (writer *BaseTargetWriter) LinkUpstream(upstream flow.GetFlow) {
	writer.mu.Lock()
	defer writer.mu.Unlock()
	writer.upstream = upstream
}

func (writer *BaseTargetWriter) GetTupleFormatter() TupleFormatter {
	return writer.tupleFormatter
}

func (writer *BaseTargetWriter) SetTupleFormatter(tupleFormatter TupleFormatter) {
	writer.tupleFormatter = tupleFormatter
}

// MultiTargetWriter is a writer which integrates multi writers, it is used when we want to write multi target together
type MultiTargetWriter struct {
	BaseTargetWriter
	targetWriters []TargetWriter
}

func (writer *MultiTargetWriter) Init() error {
	for _, t := range writer.targetWriters {
		if err := t.Init(); err != nil {
			return err
		}
	}
	return nil
}

func (writer *MultiTargetWriter) Write(ctx context.Context) error {
	upstream := writer.upstream
	for {
		data, ok := upstream.Get(ctx).(*TupleFlowData)
		if data == nil || !ok {
			break
		}
		if err := writer.WriteTuples(data.GetTuples()); err != nil {
			return err
		}
		data.Free()
	}
	return nil
}

func (writer *MultiTargetWriter) WriteTuple(tuple Tuple) error {
	for _, t := range writer.targetWriters {
		if err := t.WriteTuple(tuple); err != nil {
			return err
		}
	}
	return nil
}

func (writer *MultiTargetWriter) WriteTuples(tuples []Tuple) error {
	for _, tuple := range tuples {
		if err := writer.WriteTuple(tuple); err != nil {
			return err
		}
	}
	return nil
}

func (writer *MultiTargetWriter) Commit() error {
	for _, t := range writer.targetWriters {
		if err := t.Commit(); err != nil {
			return err
		}
	}
	return nil
}

func (writer *MultiTargetWriter) Rollback() error {
	for _, t := range writer.targetWriters {
		if err := t.Rollback(); err != nil {
			return err
		}
	}
	return nil
}

func (writer *MultiTargetWriter) Close() error {
	for _, t := range writer.targetWriters {
		if err := t.Close(); err != nil {
			return err
		}
	}
	return nil
}

func (writer *MultiTargetWriter) AddTargetWriter(targetWriter TargetWriter) {
	writer.targetWriters = append(writer.targetWriters, targetWriter)
}

func NewMultiTargetWriter() *MultiTargetWriter {
	return &MultiTargetWriter{}
}
