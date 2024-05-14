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
	currentDeliveryTag uint64
}

func (reader *QueueSourceReader) Start(ctx context.Context) (err error) {
	go reader.run(ctx)
	return
}

func (reader *QueueSourceReader) Close() {
	reader.mu.Lock()
	defer reader.mu.Unlock()
	if reader.closed {
		reader.Infof("queue source reader of job has already closed")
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
	err := reader.channel.Ack(reader.currentDeliveryTag, true)
	if err != nil {
		return err
	}
	reader.currentDeliveryTag = 0
	return nil
}

func (reader *QueueSourceReader) run(ctx context.Context) {
	var (
		err                 error
		pool                = format.NewFPool()
		metaBuffer          = &bytes.Buffer{}
		eofWhenIdleInMillis = reader.eofWhenIdleInMillis
	)
	idleTimeout := time.NewTimer(time.Duration(eofWhenIdleInMillis) * time.Millisecond)
	defer func() {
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
					reader.Infof("queue source reader stopped because eof,idle:%v ms", diff.Milliseconds())
					return
				} else {
					// eof reached, but ignored
					idleTimeout.Reset(time.Duration(eofWhenIdleInMillis) * time.Millisecond)
				}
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
					reader.Infof("queue source reader stopped because transformer error:%v", err)
					return
				} else {
					// transformer.TransformStatusReject, just drop the message
					reader.Debugf("rabbitmq transformer reject a message from queue:%s", reader.queue)
					continue
				}
			}

			var formatData *format.FData
			formatData, err = reader.formatter.FormatData(pool, nil, data, metadata, nil, string(metadata))
			if err != nil {
				reader.Errorf("error format data for queue:%s,error:%v", reader.queue, err)
				return
			}
			flowData := &common.QueueFlowData{
				DefaultFlowData: flow.DefaultFlowData{Data: []*format.FData{formatData}},
				DeliveryTag:     d.DeliveryTag,
				Queue:           reader.queue,
			}
			if r := reader.downstream.Put(ctx, flowData); r < 0 {
				return
			}
		}
	}
}

func (reader *QueueSourceReader) AfterSentToDownstream(flowData flow.FlowData) {
	data, ok := flowData.(*common.QueueFlowData)
	if !ok {
		reader.Errorf("can't cast flowData to QueueFlowData")
	}
	if data.DeliveryTag > reader.currentDeliveryTag {
		reader.currentDeliveryTag = data.DeliveryTag
	}
}
