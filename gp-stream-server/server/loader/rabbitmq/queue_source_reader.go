package rabbitmqload

import (
	"bytes"
	"context"
	"fmt"
	"time"

	"github.com/greenplum-db/gp-stream-server-plugin/transformer"
	"github.com/pivotal/gp-stream-server/plugin"
	"github.com/pivotal/gp-stream-server/server/format"
	"github.com/pivotal/gp-stream-server/server/loader/common"
	"github.com/pivotal/gp-stream-server/utils/flow"
	amqp "github.com/rabbitmq/amqp091-go"
)

var _ common.SourceReader = (*QueueSourceReader)(nil)
var _ common.BatchListener = (*QueueSourceReader)(nil)

type QueueSourceReader struct {
	RabbitMQBaseReader
	queue              string
	connection         *amqp.Connection
	channel            *amqp.Channel
	consumer           <-chan amqp.Delivery
	currentDeliveryTag int64
}

func (reader *QueueSourceReader) Start(ctx context.Context) (err error) {
	ch := make(chan common.Message)
	go reader.startConsumer(ctx, ch)
	go reader.run(ctx, ch)
	return
}

func (reader *QueueSourceReader) Close() {
	reader.mu.Lock()
	defer reader.mu.Unlock()
	if reader.closed {
		return
	}
	reader.closed = true
	err := reader.connection.Close()
	if err != nil {
		reader.Errorf("error close queue reader connection,error:%v", err)
	}
	if reader.downstream != nil {
		reader.downstream.Close()
	}
}

func (reader *QueueSourceReader) Commit() error {
	if reader.currentDeliveryTag == 0 {
		return nil
	}
	if err := reader.channel.Ack(uint64(reader.currentDeliveryTag), true); err != nil {
		return err
	}
	reader.currentDeliveryTag = 0
	return nil
}

// startConsumer will consume messages from queue, format messages, and then send messages to ch
func (reader *QueueSourceReader) startConsumer(ctx context.Context, ch chan common.Message) {
	var (
		err                 error
		pool                = format.NewFPool()
		metaBuffer          = &bytes.Buffer{}
		eofWhenIdleInMillis = reader.eofWhenIdleInMillis
		idleTimeout         = time.NewTimer(time.Duration(eofWhenIdleInMillis) * time.Millisecond)
	)
	defer func() {
		defer close(ch)
		if err != nil {
			reader.setErr(err)
		}
		idleTimeout.Stop()
		reader.downstream.Close()
	}()

	// use lastReceivedTimestamp to record the last timestamp when we receive message
	// this can avoid to reset/create idleTimeout in every loop
	lastReceivedTimestamp := time.Now()
	for {
		select {
		case now := <-idleTimeout.C:
			diff := now.Sub(lastReceivedTimestamp)
			// eof reached
			if diff.Milliseconds() > eofWhenIdleInMillis {
				if reader.quitAtEof || now.UnixMilli() > reader.quitAtEofAfterTimestamp {
					reader.Infof("queue source reader stopped because eof,idle: %v ms", diff.Milliseconds())
					return
				}
				// eof reached, but ignored
				idleTimeout.Reset(time.Duration(eofWhenIdleInMillis) * time.Millisecond)
			} else {
				// reset timeout to lastReceivedTimestamp+eofWhenIdleInMillis
				// x = lastReceivedTimestamp + eofWhenIdleInMillis - now = eofWhenIdleInMillis - diff
				idleTimeout.Reset(time.Duration(eofWhenIdleInMillis-diff.Milliseconds()) * time.Millisecond)
			}
		case <-ctx.Done():
			// job finished
			reader.Infof("queue source reader stopped by user")
			return
		case d, ok := <-reader.consumer:
			if !ok {
				// reader closed
				return
			}
			lastReceivedTimestamp = time.Now()
			data := d.Body
			if reader.useMeta {
				metaBuffer.Reset()
				fmt.Fprintf(metaBuffer, `{"queue": "%v", "messageId": "%s","correlationId": "%s","timestamp":%v}`,
					reader.queue, d.MessageId, d.CorrelationId, d.Timestamp.UnixMilli())
			}
			metadata := metaBuffer.Bytes()

			if reader.transformer != nil {
				var rejected bool
				if data, rejected, err = reader.transform(data); err != nil {
					return
				}
				if rejected {
					continue
				}
			}
			var (
				formatter  = reader.formatter
				formatData *format.FData
			)
			if formatData, err = formatter.FormatData(pool, nil, data, metadata, nil, string(metadata)); err != nil {
				reader.Errorf("error format data for queue:%s,error: %v", reader.queue, err)
				return
			}

			select {
			case ch <- common.Message{
				Data:   formatData,
				Offset: int64(d.DeliveryTag),
			}:
			case <-ctx.Done():
				return
			}
		}
	}
}

// run will read messages from ch and send them to reader's downstream
func (reader *QueueSourceReader) run(ctx context.Context, ch chan common.Message) {
	var (
		batchReader = common.NewBatchReader(reader.pollSize, reader.pollTimeout, ch)
		queue       = reader.queue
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
			flowData := common.NewQueueFlowData(data).
				WithQueue(queue).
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

func (reader *QueueSourceReader) transform(input []byte) (output []byte, rejected bool, err error) {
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
		reader.Infof("queue source reader stopped because transformer error:%v", err)
		return
	}
	// transformer.TransformStatusReject, just drop the message
	reader.Debugf("rabbitmq transformer rejects a message from queue:%s", reader.queue)
	rejected = true
	return
}

func (reader *QueueSourceReader) AfterSentToDownstream(flowData flow.FlowData) {
	data, ok := flowData.(*common.QueueFlowData)
	if !ok {
		reader.Errorf("can't cast flowData to QueueFlowData")
	}
	if data.EndOffset > reader.currentDeliveryTag {
		reader.currentDeliveryTag = data.EndOffset
	}
}
