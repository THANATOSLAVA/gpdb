package kafka

import (
	"unsafe"
)

/*
#include <librdkafka/rdkafka.h>
#include <stdlib.h>

typedef struct message_contiainer
{
	rd_kafka_message_t** msgs;
	size_t count;
} message_contiainer;

void init_container(message_contiainer* container, size_t count)
{
	container->count = count;
	container->msgs = malloc(sizeof(rd_kafka_message_t*) * count);
}

void free_container_messages(message_contiainer* container)
{
	free(container->msgs);
}

ssize_t consume_messages(rd_kafka_topic_t *rkt, int32_t partition,
				int timeout_ms, message_contiainer* container)
{
	return rd_kafka_consume_batch(rkt, partition, timeout_ms,
		container->msgs, container->count);
}

void destroy_messages(rd_kafka_message_t **msgs, ssize_t count)
{
	for (ssize_t i = 0; i < count; i++)
	{
		rd_kafka_message_destroy(msgs[i]);
	}
}
*/
import "C"

// MessageContainer is contains preallocated space for rd_kafka_message_t*,
// This is used for each worker to retrieve and destroy kafka messages in batch.
type MessageContainer struct {
	container C.message_contiainer
	count     int
}

func NewMessageContainer(batchSize int) *MessageContainer {
	c := &MessageContainer{}
	C.init_container(&c.container, C.size_t(batchSize))
	return c
}

func (mc *MessageContainer) Putback() {
	C.destroy_messages(mc.container.msgs, C.ssize_t(mc.count))
}

func (mc *MessageContainer) Destroy() {
	C.free_container_messages(&mc.container)
}

// getMessage converts C kafka message array to go version.
func (mc *MessageContainer) getMessage() []*C.rd_kafka_message_t {
	slice := (*[1 << 30]*C.rd_kafka_message_t)(unsafe.Pointer(mc.container.msgs))[:mc.count:mc.count]
	return slice
}

type LegacyConsumer struct {
	rk        *C.rd_kafka_t
	rkt       *C.rd_kafka_topic_t
	partition int32
	topic     string
}

// Strings returns a human readable name for a Consumer instance
func (c *LegacyConsumer) String() string {
	return "LegacyConsumer"
}

func (c *LegacyConsumer) Close() error {
	if c.rkt != nil {
		C.rd_kafka_topic_destroy(c.rkt)
		//C.rd_kafka_consumer_close(c.rk)
	}
	C.rd_kafka_destroy(c.rk)

	return nil
}

// ConsumeStart starts polling messages from kafka broker. C library rdkafka will
// collect some messages queue first, waiting for queries.
func (c *LegacyConsumer) ConsumeStart(partition int32, offset Offset) error {
	if C.rd_kafka_consume_start(c.rkt, C.int32_t(partition), C.int64_t(offset)) != 0 {
		return newErrorFromString(ErrorCode(C.rd_kafka_last_error()), "rd_kafka_consume_start failed")
	}

	return nil
}

// ConsumeStop stops polling messages from kafka broker.
func (c *LegacyConsumer) ConsumeStop(partition int32) {
	C.rd_kafka_consume_stop(c.rkt, C.int32_t(partition))
}

// PollBatch queryies consumer for available messages. Funciton will return
// either enough of messages are collected or timeout reached.
// Caller is responsible for calling Putback of MessageContainer before the
// next call to PollBatch
func (c *LegacyConsumer) PollBatch(partition int32, timemoutMs int, mc *MessageContainer) []Event {
	if c.rkt == nil {
		return nil
	}

	if mc.container.count <= 0 {
		return nil
	}
	C.rd_kafka_poll(c.rk, C.int(0))

	count := C.consume_messages(c.rkt, C.int32_t(partition), C.int(timemoutMs), &mc.container)
	mc.count = int(count)
	if count > 0 {
		messages := mc.getMessage()
		events := make([]Event, count)
		for i := 0; i < int(count); i++ {
			events[i] = c.buildMessage(messages[i])
		}
		return events
	}
	return nil
}

// buildMessage converts C kafka message to Go version.
func (c *LegacyConsumer) buildMessage(cmsg *C.rd_kafka_message_t) Event {
	if cmsg.err == 0 {
		msg := &Message{}
		msg.TopicPartition.Topic = &c.topic
		msg.TopicPartition.Partition = int32(cmsg.partition)
		msg.TopicPartition.Offset = Offset(cmsg.offset)
		if cmsg.payload != nil {
			msg.Value = C.GoBytes(unsafe.Pointer(cmsg.payload), C.int(cmsg.len))
		}
		if cmsg.key != nil {
			msg.Key = C.GoBytes(unsafe.Pointer(cmsg.key), C.int(cmsg.key_len))
		}
		return msg
	} else if cmsg.err == C.RD_KAFKA_RESP_ERR__PARTITION_EOF {

		//crktpar := C.rd_kafka_event_topic_partition(rkev)
		return PartitionEOF{
			Topic:     &c.topic,
			Partition: int32(cmsg.partition),
			Offset:    Offset(cmsg.offset),
		}
	} else {
		return newError(cmsg.err)
	}
}

// NewLegacyBatchConsumer creates a LegacyConsumer
func NewLegacyBatchConsumer(conf *ConfigMap, topic string) (*LegacyConsumer, error) {
	err := versionCheck()
	if err != nil {
		return nil, err
	}

	c := &LegacyConsumer{
		topic: topic,
	}

	cConf, err := conf.convert()
	if err != nil {
		return nil, err
	}
	cErrstr := (*C.char)(C.malloc(C.size_t(256)))
	defer C.free(unsafe.Pointer(cErrstr))

	C.rd_kafka_conf_set_events(cConf, C.RD_KAFKA_EVENT_REBALANCE|C.RD_KAFKA_EVENT_OFFSET_COMMIT|C.RD_KAFKA_EVENT_STATS)

	c.rk = C.rd_kafka_new(C.RD_KAFKA_CONSUMER, cConf, cErrstr, 256)
	if c.rk == nil {
		return nil, newErrorFromCString(C.RD_KAFKA_RESP_ERR__INVALID_ARG, cErrstr)
	}
	ctopic := C.CString(topic)
	c.rkt = C.rd_kafka_topic_new(c.rk, ctopic, nil)
	C.free(unsafe.Pointer(ctopic))
	if c.rkt == nil {
		return nil, newErrorFromString(ErrorCode(C.rd_kafka_last_error()), "rd_kafka_topic_new failed")
	}

	return c, nil
}
