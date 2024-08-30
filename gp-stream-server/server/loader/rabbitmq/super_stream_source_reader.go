package rabbitmqload

import (
	"bytes"
	"context"
	"fmt"
	"sync/atomic"
	"time"
	_ "unsafe"

	"github.com/greenplum-db/gp-stream-server-plugin/transformer"
	"github.com/pivotal/gp-stream-server/plugin"
	"github.com/pivotal/gp-stream-server/server/format"
	"github.com/pivotal/gp-stream-server/server/loader/common"
	"github.com/pivotal/gp-stream-server/utils/flow"
	"github.com/rabbitmq/rabbitmq-stream-go-client/pkg/amqp"
	"github.com/rabbitmq/rabbitmq-stream-go-client/pkg/stream"
)

var _ common.SourceReader = (*SuperStreamSourceReader)(nil)
var _ common.BatchListener = (*SuperStreamSourceReader)(nil)

type SuperStreamSourceReader struct {
	RabbitMQBaseReader
	environment     *stream.Environment
	consumerOptions *stream.SuperStreamConsumerOptions
	consumer        *stream.SuperStreamConsumer
	superStream     string
	partitions      []string

	// startOffsets stores the mapping: partition -> start offset
	// when a consumer is promoted to be active, we should make the consumer to consume messages from its start offset
	startOffsets map[string]stream.OffsetSpecification

	// currentOffsets stores the mapping of partition(stream) -> offset
	// We don't use a lock to guard currentOffsets,
	// because it's updated only by one goroutine when batch is executed
	// and read only by one goroutine too when batch is finished,
	// there is already an explicit barrier between batch is executed and batch is finished,
	// so the visibility can be guaranteed too.
	currentOffsets map[string]int64
}

func (reader *SuperStreamSourceReader) Commit() error {
	var (
		consumers []*stream.Consumer
		partition string
		err       error
	)
	consumers = getConsumers(reader.consumer)
	for _, consumer := range consumers {
		partition = consumer.GetStreamName()
		if offset, ok := reader.currentOffsets[partition]; ok && offset >= 0 {
			if err = consumer.StoreCustomOffset(offset); err != nil {
				return err
			}
		}
	}
	return nil
}

func (reader *SuperStreamSourceReader) Start(ctx context.Context) (err error) {
	reader.Infof("rabbitmq super stream reader start")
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

// startConsumer will start a consumer which will consume messages from super stream, format messages, and then send messages to ch
func (reader *SuperStreamSourceReader) startConsumer(ctx context.Context, ch chan common.Message) error {
	var (
		superStream = reader.superStream
		options     = reader.consumerOptions
		env         = reader.environment
		pool        = format.NewFPool()
		// lastReceivedTimestamp is used to detect eof
		lastReceivedTimestamp = time.Now().UnixMilli()
		singleActiveConsumer  *stream.SingleActiveConsumer
		err                   error
	)
	messageHandler := func(consumerContext stream.ConsumerContext, d *amqp.Message) {
		reader.handleMessage(ctx, &lastReceivedTimestamp, pool, consumerContext.Consumer, d, ch)
	}

	singleActiveConsumer = stream.NewSingleActiveConsumer(func(partition string, isActive bool) stream.OffsetSpecification {
		// if there are multi consumers, only one should be active,
		// this function is invoked when consumer becomes active or inactive，
		// and if it is active, this is the chance to tell consumer where should it start to consume messages.
		// note: we don't plan to support multi switches between active and inactive during one start.
		// because we only init the startOffsets once when job is started,
		// ideally we should query the history table now instead of when job is started,
		// but we can't handle the non-idempotent force-reset options well if this function is invoked multi times.
		reader.Infof("consumer for super stream: %s, partition: %s status changed, active: %t",
			superStream, partition, isActive)
		if !isActive {
			return stream.OffsetSpecification{}.Offset(-1)
		}
		// read and remove the startOffset from startOffsets,
		// so if consumer for partition becomes active twice, we can be aware and stop the job
		if offset, ok := reader.removeStartOffset(partition); ok {
			return offset
		}
		reader.Warnf("no startOffset found for super stream: %s, partition: %s", superStream, partition)
		reader.downstream.Close()
		return stream.OffsetSpecification{}.Offset(-1)
	})
	options.SetSingleActiveConsumer(singleActiveConsumer)
	if reader.consumer, err = env.NewSuperStreamConsumer(superStream, messageHandler, options); err != nil {
		return err
	}
	if reader.quitAtEof || reader.quitAtEofAfterTimestamp != infiniteTime {
		// this goroutine will exit if any partition is closed or eof is detected
		// the size of NotifyPartitionClose channel should be the count of partitions so the sender will not be blocked
		go reader.detectEOF(&lastReceivedTimestamp, reader.consumer.NotifyPartitionClose(len(reader.partitions)))
	}
	return nil
}

// handleMessage handles a received message
// note: this method will be invoked by multi consumers concurrently
func (reader *SuperStreamSourceReader) handleMessage(ctx context.Context, lastReceivedTimestamp *int64, pool *format.FPool,
	consumer *stream.Consumer, d *amqp.Message, ch chan common.Message) {
	var (
		metaBuffer  = &bytes.Buffer{}
		offset      = consumer.GetOffset()
		superStream = reader.superStream
		partition   = consumer.GetStreamName()
		err         error
	)
	defer func() {
		if err != nil {
			reader.setErr(err)
		}
	}()
	// update the latest timestamp once we receive a new message
	atomic.StoreInt64(lastReceivedTimestamp, time.Now().UnixMilli())
	if reader.useMeta {
		fmt.Fprintf(metaBuffer, `{"superStream": "%v","partition": "%v", "offset": %v}`, superStream, partition, offset)
	}
	var (
		metadata = metaBuffer.Bytes()
		data     = d.GetData()
		rejected bool
	)
	if reader.transformer != nil {
		if data, rejected, err = reader.transform(data, superStream, partition); err != nil || rejected {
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
		Data:      formatData,
		Partition: partition,
		Offset:    offset,
	}:
	case <-ctx.Done():
		return
	}
}

// transform transforms the input data to output data according to the transformFunc
func (reader *SuperStreamSourceReader) transform(input []byte, superStream, partition string) (output []byte, rejected bool, err error) {
	transformContext := &plugin.DefaultTransformerContextImpl{}
	transformContext.SetLogger(reader)
	transformContext.SetInput(input)
	transformContext.SetProperties(reader.transformerProperties)
	reader.transformer.GetTransformFunc()(transformContext)

	var status = transformContext.GetTransformStatus()
	if status == transformer.TransformStatusAccept {
		return transformContext.GetOutput(), false, nil
	}
	if status == transformer.TransformStatusError {
		err = transformContext.GetError()
		reader.Infof("super stream source reader stopped because transformer error: %v", err)
		reader.downstream.Close()
		return nil, false, err
	}
	// transformer.TransformStatusReject, just drop the message
	reader.Debugf("rabbitmq transformer rejects a message from super stream: %s, partition: %s",
		superStream, partition)
	return nil, true, nil
}

// detectEOF detects the eof
func (reader *SuperStreamSourceReader) detectEOF(lastReceivedTimestamp *int64, partitionClosed chan stream.CPartitionClose) bool {
	idleTimeout := time.NewTimer(time.Duration(reader.eofWhenIdleInMillis) * time.Millisecond)
	defer idleTimeout.Stop()
	for {
		select {
		case t := <-idleTimeout.C:
			var (
				now  = t.UnixMilli()
				diff = now - atomic.LoadInt64(lastReceivedTimestamp)
			)
			// eof reached
			if diff > reader.eofWhenIdleInMillis {
				if reader.quitAtEof || now > reader.quitAtEofAfterTimestamp {
					reader.Infof("super stream source reader stopped because eof,idle: %d ms", diff)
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
		case <-partitionClosed:
			return false
		}
	}
}

func (reader *SuperStreamSourceReader) removeStartOffset(partition string) (offset stream.OffsetSpecification, ok bool) {
	// need a lock because it may be invoked by multi partition consumers
	reader.mu.Lock()
	defer reader.mu.Unlock()
	if offset, ok = reader.startOffsets[partition]; ok {
		delete(reader.startOffsets, partition)
	}
	return offset, ok
}

// run will read messages from ch and send them to reader's downstream
func (reader *SuperStreamSourceReader) run(ctx context.Context, ch chan common.Message) {
	var (
		batchReader = common.NewBatchReader(reader.pollSize, reader.pollTimeout, ch)
		superStream = reader.superStream
		downstream  = reader.downstream

		statistics map[string]*common.PartitionStatistics
		afterRead  = func(message common.Message) {
			if ps, ok := statistics[message.Partition]; ok {
				ps.MessageCount++
				ps.MessageSize += int64(message.Data.Len())
				ps.EndOffset = message.Offset
			} else {
				ps = &common.PartitionStatistics{
					MessageCount: 1,
					MessageSize:  int64(message.Data.Len()),
					BeginOffset:  message.Offset,
					EndOffset:    message.Offset,
				}
				statistics[message.Partition] = ps
			}
		}
	)
	for {
		statistics = make(map[string]*common.PartitionStatistics)
		data, finished := batchReader.Read(ctx, afterRead)
		if len(data) > 0 {
			flowData := common.NewSuperStreamFlowData(data).
				WithSuperStream(superStream).
				WithStatistics(statistics)
			if r := downstream.Put(ctx, flowData); r < 0 {
				return
			}
		}
		if finished {
			return
		}
	}
}

func (reader *SuperStreamSourceReader) Close() {
	reader.mu.Lock()
	defer reader.mu.Unlock()
	if reader.closed {
		return
	}
	reader.closed = true
	// note: super stream consumer is a little different with stream consumer
	// for stream consumer, when env is closed, stream consumer is closed too;
	// for super stream consumer, we must invoke Close() explicitly, otherwise it will cause a goroutine leakage
	if consumer := reader.consumer; consumer != nil {
		if err := consumer.Close(); err != nil {
			reader.Errorf("error close super stream consumer,error: %v", err)
		}
	}
	if env := reader.environment; env != nil {
		if err := env.Close(); err != nil {
			reader.Errorf("error close super stream client environment,error: %v", err)
		}
	}
	if reader.downstream != nil {
		reader.downstream.Close()
	}
}

func (reader *SuperStreamSourceReader) AfterSentToDownstream(flowData flow.FlowData) {
	var (
		data *common.SuperStreamFlowData
		ok   bool
	)
	if data, ok = flowData.(*common.SuperStreamFlowData); !ok {
		// should not reach here...
		reader.Errorf("can't cast flowData to SuperStreamFlowData")
	}
	for partition, ps := range data.GetStatistics() {
		if currentOffset := reader.currentOffsets[partition]; ps.EndOffset > currentOffset {
			reader.currentOffsets[partition] = ps.EndOffset
		}
	}
}

// getConsumers is a private method in SuperStreamConsumer
// we can use go:linkname to access it...
//
//go:linkname getConsumers github.com/rabbitmq/rabbitmq-stream-go-client/pkg/stream.(*SuperStreamConsumer).getConsumers
func getConsumers(_ *stream.SuperStreamConsumer) []*stream.Consumer
