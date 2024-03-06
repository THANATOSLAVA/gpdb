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
	"github.com/rabbitmq/rabbitmq-stream-go-client/pkg/stream"
)

var _ common.SourceReader = (*StreamSourceReader)(nil)
var _ common.BatchListener = (*StreamSourceReader)(nil)

type StreamSourceReader struct {
	RabbitMQBaseReader
	environment     *stream.Environment
	consumerOptions *stream.ConsumerOptions
	consumer        *stream.Consumer
	stream          string
	currentOffset   int64
}

func (reader *StreamSourceReader) Commit() error {
	if reader.currentOffset >= 0 {
		return reader.consumer.StoreCustomOffset(reader.currentOffset)
	}
	return nil
}

func (reader *StreamSourceReader) Start(ctx context.Context) (err error) {
	reader.Infof("rabbitmq stream reader start")
	pool := format.NewFPool()
	metaBuffer := &bytes.Buffer{}

	// lastReceivedTimestamp is used to detect eof
	lastReceivedTimestamp := time.Now().UnixMilli()

	messageHandler := func(consumerContext stream.ConsumerContext, d *amqp.Message) {
		reader.handleMessage(ctx, &lastReceivedTimestamp, pool, metaBuffer, consumerContext, d)
	}

	// just start one consumer, even if multi consumers are started, only one is active because of SAC mechanism
	// see https://blog.rabbitmq.com/posts/2022/07/rabbitmq-3-11-feature-preview-single-active-consumer-for-streams/
	if reader.consumer, err = reader.environment.NewConsumer(reader.stream, messageHandler, reader.consumerOptions); err != nil {
		return
	}
	if reader.quitAtEof || reader.quitAtEofAfterTimestamp != infiniteTime {
		// this goroutine will exit if consumer is closed or eof is detected
		go reader.detectEOF(&lastReceivedTimestamp, reader.consumer.NotifyClose())
	}
	go func() {
		<-ctx.Done()
		reader.downstream.Close()
	}()
	return
}

// handleMessage handles a received message
func (reader *StreamSourceReader) handleMessage(ctx context.Context, lastReceivedTimestamp *int64, pool *format.FPool,
	metaBuffer *bytes.Buffer, consumerContext stream.ConsumerContext, d *amqp.Message) {
	var err error
	defer func() {
		if err != nil {
			reader.setErr(err)
		}
	}()
	offset := consumerContext.Consumer.GetOffset()
	// update the latest timestamp once we receive a new message
	atomic.StoreInt64(lastReceivedTimestamp, time.Now().UnixMilli())
	if reader.useMeta {
		metaBuffer.Reset()
		fmt.Fprintf(metaBuffer, `{"stream": "%v", "offset": %v}`, reader.stream, offset)
	}
	metadata := metaBuffer.Bytes()

	data := d.GetData()
	if reader.transformer != nil {
		transformContext := &plugin.DefaultTransformerContextImpl{}
		transformContext.SetLogger(reader)
		transformContext.SetInput(data)
		transformContext.SetProperties(reader.transformerProperties)
		reader.transformer.GetTransformFunc()(transformContext)

		transformStatus := transformContext.GetTransformStatus()
		if transformStatus == transformer.TransformStatusAccept {
			data = transformContext.GetOutput()
		} else if transformStatus == transformer.TransformStatusError {
			err = transformContext.GetError()
			reader.Infof("stream source reader stopped because transformer error:%v", err)
			reader.downstream.Close()
			return
		} else {
			// transformer.TransformStatusReject, just drop the message
			reader.Debugf("rabbitmq transformer reject a message from stream:%s", reader.stream)
			return
		}
	}

	formatData, err := reader.formatter.FormatData(pool, nil, data, metadata, nil, string(metadata))
	if err != nil {
		reader.downstream.Close()
		return
	}
	flowData := &common.StreamFlowData{
		DefaultFlowData: flow.DefaultFlowData{Data: []*format.FData{formatData}},
		Offset:          offset,
		Stream:          reader.stream,
	}
	if r := reader.downstream.Put(ctx, flowData); r < 0 {
		// if ctx is done, r<0 and then exits
		reader.downstream.Close()
	}
}

// detectEOF detects the eof
func (reader *StreamSourceReader) detectEOF(lastReceivedTimestamp *int64, consumerClosed stream.ChannelClose) bool {
	idleTimeout := time.NewTimer(time.Duration(reader.eofWhenIdleInMillis) * time.Millisecond)
	defer idleTimeout.Stop()
	for {
		select {
		case t := <-idleTimeout.C:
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
		case <-consumerClosed:
			return false
		}
	}
}

func (reader *StreamSourceReader) Close() {
	reader.mu.Lock()
	defer reader.mu.Unlock()
	if reader.closed {
		reader.Infof("stream source reader of job has already closed")
		return
	}
	reader.closed = true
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
	if data.Offset > reader.currentOffset {
		reader.currentOffset = data.Offset
	}
}
