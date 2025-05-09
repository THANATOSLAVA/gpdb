package rabbitmqload

import (
	"bytes"
	"context"
	"fmt"
	"sync/atomic"
	"time"

	"github.com/greenplum-db/gp-stream-server-plugin/transformer"
	"github.com/pivotal/gp-stream-server/plugin"
	"github.com/pivotal/gp-stream-server/server/format"
	"github.com/pivotal/gp-stream-server/server/loader/common"
	"github.com/pivotal/gp-stream-server/utils/flow"
	"github.com/rabbitmq/rabbitmq-stream-go-client/pkg/amqp"
	"github.com/rabbitmq/rabbitmq-stream-go-client/pkg/ha"
	"github.com/rabbitmq/rabbitmq-stream-go-client/pkg/stream"
)

var _ common.SourceReader = (*StreamSourceReader)(nil)
var _ common.BatchListener = (*StreamSourceReader)(nil)

type StreamSourceReader struct {
	RabbitMQBaseReader
	environment     *stream.Environment
	consumerOptions *stream.ConsumerOptions
	haConsumer      *ha.ReliableConsumer
	stream          string
	currentOffset   int64
}

func (reader *StreamSourceReader) Commit() error {
	if reader.currentOffset >= 0 {
		return reader.environment.StoreOffset(reader.consumerOptions.ConsumerName, reader.stream, reader.currentOffset)
	}
	return nil
}

func (reader *StreamSourceReader) Start(ctx context.Context) (err error) {
	reader.Infof("rabbitmq stream reader start")
	ch := make(chan common.Message)
	if err = reader.startConsumer(ctx, ch); err != nil {
		return err
	}
	go reader.run(ctx, ch)
	go func() {
		<-ctx.Done()
		reader.downstream.Close()
	}()
	return
}

// startConsumer will start a consumer which will consume messages from stream, format messages, and then send messages to ch
func (reader *StreamSourceReader) startConsumer(ctx context.Context, ch chan common.Message) error {
	var (
		pool       = format.NewFPool()
		metaBuffer = &bytes.Buffer{}
		// lastReceivedTimestamp is used to detect eof
		lastReceivedTimestamp = time.Now().UnixMilli()
		err                   error
	)
	messageHandler := func(consumerContext stream.ConsumerContext, d *amqp.Message) {
		reader.handleMessage(ctx, &lastReceivedTimestamp, pool, metaBuffer, consumerContext, d, ch)
	}
	// just start one consumer, even if multi consumers are started, only one is active because of SAC mechanism
	// see https://blog.rabbitmq.com/posts/2022/07/rabbitmq-3-11-feature-preview-single-active-consumer-for-streams/
	if reader.haConsumer, err = ha.NewReliableConsumer(reader.environment, reader.stream, reader.consumerOptions, messageHandler); err != nil {
		return err
	}
	if reader.quitAtEof || reader.quitAtEofAfterTimestamp != infiniteTime {
		// this goroutine will exit if consumer is closed or eof is detected
		go reader.detectEOF(&lastReceivedTimestamp)
	}
	return nil
}

// handleMessage handles a received message
func (reader *StreamSourceReader) handleMessage(ctx context.Context, lastReceivedTimestamp *int64, pool *format.FPool,
	metaBuffer *bytes.Buffer, consumerContext stream.ConsumerContext, d *amqp.Message, ch chan common.Message) {
	var (
		offset = consumerContext.Consumer.GetOffset()
		err    error
	)
	defer func() {
		if err != nil {
			reader.setErr(err)
		}
	}()
	// update the latest timestamp once we receive a new message
	atomic.StoreInt64(lastReceivedTimestamp, time.Now().UnixMilli())
	if reader.useMeta {
		metaBuffer.Reset()
		fmt.Fprintf(metaBuffer, `{"stream": "%v", "offset": %v}`, reader.stream, offset)
	}
	metadata := metaBuffer.Bytes()

	data := d.GetData()
	if reader.transformer != nil {
		var rejected bool
		if data, rejected, err = reader.transform(data); err != nil || rejected {
			return
		}
	}

	formatData, err := reader.formatter.FormatData(pool, nil, data, metadata, nil, string(metadata))
	if err != nil {
		reader.downstream.Close()
		return
	}

	select {
	case ch <- common.Message{
		Data:   formatData,
		Offset: offset,
	}:
	case <-ctx.Done():
		return
	}
}

func (reader *StreamSourceReader) transform(input []byte) (output []byte, rejected bool, err error) {
	transformContext := &plugin.DefaultTransformerContextImpl{}
	transformContext.SetLogger(reader)
	transformContext.SetInput(input)
	transformContext.SetProperties(reader.transformerProperties)
	reader.transformer.GetTransformFunc()(transformContext)

	transformStatus := transformContext.GetTransformStatus()
	if transformStatus == transformer.TransformStatusAccept {
		output = transformContext.GetOutput()
		return
	}
	if transformStatus == transformer.TransformStatusError {
		err = transformContext.GetError()
		reader.Infof("stream source reader stopped because transformer error: %v", err)
		reader.downstream.Close()
		return
	}
	// transformer.TransformStatusReject, just drop the message
	reader.Debugf("rabbitmq transformer rejects a message from stream: %s", reader.stream)
	rejected = true
	return
}

// detectEOF detects the eof
func (reader *StreamSourceReader) detectEOF(lastReceivedTimestamp *int64) bool {
	idleTimeout := time.NewTimer(time.Duration(reader.eofWhenIdleInMillis) * time.Millisecond)
	defer idleTimeout.Stop()
	for t := range idleTimeout.C {
		now := t.UnixMilli()
		diff := now - atomic.LoadInt64(lastReceivedTimestamp)
		// eof reached
		if diff > reader.eofWhenIdleInMillis {
			if reader.quitAtEof || now > reader.quitAtEofAfterTimestamp {
				reader.Infof("stream source reader stopped because eof,idle:%d ms", diff)
				reader.downstream.Close()
				return true
			} else {
				// eof reached, but ignored
				idleTimeout.Reset(time.Duration(reader.eofWhenIdleInMillis) * time.Millisecond)
			}
		} else {
			// reset timeout to lastReceivedTimestamp+eofWhenIdleInMillis
			// x = lastReceivedTimestamp + eofWhenIdleInMillis - now = eofWhenIdleInMillis - diff
			idleTimeout.Reset(time.Duration(reader.eofWhenIdleInMillis-diff) * time.Millisecond)
		}
	}
	return false
}

// run will read messages from ch and send them to reader's downstream
func (reader *StreamSourceReader) run(ctx context.Context, ch chan common.Message) {
	var (
		batchReader = common.NewBatchReader(reader.pollSize, reader.pollTimeout, ch)
		stream      = reader.stream
		downstream  = reader.downstream

		beginOffset int64
		endOffset   int64
		afterRead   = func(message common.Message) {
			if beginOffset == -1 {
				beginOffset = message.Offset
			}
			endOffset = message.Offset
		}
	)
	for {
		beginOffset = -1
		endOffset = 0
		data, finished := batchReader.Read(ctx, afterRead)
		if len(data) > 0 {
			flowData := common.NewStreamFlowData(data).
				WithStream(stream).
				WithBeginOffset(beginOffset).
				WithEndOffset(endOffset)
			if r := downstream.Put(ctx, flowData); r < 0 {
				return
			}
		}
		if finished {
			return
		}
	}
}

func (reader *StreamSourceReader) Close() {
	reader.mu.Lock()
	defer reader.mu.Unlock()
	if reader.closed {
		return
	}
	reader.closed = true
	reader.haConsumer.Close()
	if reader.environment != nil {
		// when closing environment, consumers are also closed
		err := reader.environment.Close()
		if err != nil {
			reader.Errorf("error close stream client environment,error:%v", err)
		}
	}
	if reader.downstream != nil {
		reader.downstream.Close()
	}
}

func (reader *StreamSourceReader) AfterSentToDownstream(flowData flow.FlowData) {
	data, ok := flowData.(*common.StreamFlowData)
	if !ok {
		reader.Errorf("can't cast flowData to StreamFlowData")
	}
	if data.EndOffset > reader.currentOffset {
		reader.currentOffset = data.EndOffset
	}
}
