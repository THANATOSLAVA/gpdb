package common

import (
	"context"
	"github.com/pivotal/gp-stream-server/utils/flow"
)

// SourceReader reads data from source, which would be:
// 1.rabbitmq queue
// 2.rabbitmq stream
// 3.rabbitmq super stream
// and push the data to its downstream
type SourceReader interface {

	// LinkDownstream links downstream with SourceReader,
	//then SourceReader will read data from source and then push them to the downstream
	LinkDownstream(downstream flow.PutFlow)

	// Start starts the reader, then the reader starts to read data from upstream and push data to downstream
	// This method should be async and return asap
	Start(ctx context.Context) error

	// Close closes the reader and tells downstream no more data would be sent
	// This method should be idempotent and can be called multi times safely
	Close()

	// Commit sends a feedback to the source to indicate the previous readings are success and the cursor can move forward
	// 	for kafka, it amounts to commit offset
	// 	for rabbitmq amqp, it amounts to ack
	// 	for rabbitmq stream, it amounts to store offset
	// The source reader should maintain the latest success cursors in memory and when Commit is called, it flushes them to the source
	Commit() error

	// DataSentToDownstream is a callback which will be called when data is sent to downstream
	DataSentToDownstream(data flow.FlowData)
}
