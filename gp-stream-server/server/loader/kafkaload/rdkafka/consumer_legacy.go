package rdkafka

import (
	"errors"
	"fmt"
	"unsafe"
)

// #cgo pkg-config: rdkafka
// #include <librdkafka/rdkafka.h>
// #include <stdlib.h>
//
// typedef struct message_container
// {
// 	rd_kafka_message_t** msgs;
// 	size_t count;
// } message_container;
//
// void init_container(message_container* container, size_t count)
// {
// 	container->count = count;
// 	container->msgs = malloc(sizeof(rd_kafka_message_t*) * count);
// }
//
// void reset_container_size(message_container* container, size_t count)
// {
//	container->count = count;
// }
// void free_container_messages(message_container* container)
// {
// 	free(container->msgs);
// }
//
// ssize_t consume_messages(rd_kafka_topic_t *rkt, int32_t partition,
// 				int timeout_ms, message_container* container)
// {
// 	return rd_kafka_consume_batch(rkt, partition, timeout_ms,
// 		container->msgs, container->count);
// }
//
// void destroy_messages(rd_kafka_message_t **msgs, ssize_t count)
// {
// 	ssize_t i;
// 	for (i = 0; i < count; i++)
// 	{
// 		rd_kafka_message_destroy(msgs[i]);
// 	}
// }
import "C"

const (
	NoError           = C.RD_KAFKA_RESP_ERR_NO_ERROR
	ErrPartitionEOF   = C.RD_KAFKA_RESP_ERR__PARTITION_EOF
	ErrControlMessage = C.RD_KAFKA_RESP_ERR__CONTROL_MESSAGE

	defaultErrorStrSize = 256
	InvalidTimestamp    = -1
)

var ERROR_TIME_NOT_AVAILABLE = errors.New("Timestamp of message is not available")

func getLastErrorString() string {
	return C.GoString(C.rd_kafka_err2str(C.rd_kafka_last_error()))
}

func GetErrorStringFromCode(code errorCode) string {
	return C.GoString(C.rd_kafka_err2str(C.rd_kafka_resp_err_t(code)))
}

type errorCode int

type Message struct {
	Key       []byte
	Value     []byte
	Partition int32
	Offset    int64
	Topic     *string
	Ts        int64
	Err       errorCode
}

// MessageContainer is contains preallocated space for rd_kafka_message_t*,
// This is used for each worker to retrieve and destroy kafka messages in batch.
type MessageContainer struct {
	container C.message_container
	count     int
}

func NewMessageContainer(batchSize int) *MessageContainer {
	mc := &MessageContainer{}
	C.init_container(&mc.container, C.size_t(batchSize))
	mc.count = -1
	return mc
}

func (mc *MessageContainer) Putback() {
	C.destroy_messages(mc.container.msgs, C.ssize_t(mc.count))
	mc.count = -1
}

func (mc *MessageContainer) ResetContainerSize(batchSize int) error {
	if C.size_t(batchSize) > mc.container.count {
		return fmt.Errorf("reset container size failed! batchSize %d", batchSize)
	}
	C.reset_container_size(&mc.container, C.size_t(batchSize))
	return nil
}

func (mc *MessageContainer) Destroy() {
	C.free_container_messages(&mc.container)
}

// getMessage converts C kafka message array to go version.
func (mc *MessageContainer) getMessage() []*C.rd_kafka_message_t {
	slice := (*[1 << 30]*C.rd_kafka_message_t)(unsafe.Pointer(mc.container.msgs))[:mc.count:mc.count]
	return slice
}

func GetMsgTimestamp(msg *C.rd_kafka_message_t) int64 {
	rdtype := new(C.rd_kafka_timestamp_type_t)
	timestamp := C.rd_kafka_message_timestamp(msg, rdtype)
	status := uint32(*rdtype)
	if status == 0 {
		return InvalidTimestamp
	}
	return int64(timestamp)
}

type LegacyConsumer struct {
	rk    *C.rd_kafka_t
	rkt   *C.rd_kafka_topic_t
	topic string
}

func (c *LegacyConsumer) Close() error {
	if c.rkt != nil {
		C.rd_kafka_topic_destroy(c.rkt)
	}
	C.rd_kafka_destroy(c.rk)
	return nil
}

// ConsumeStart starts polling messages from kafka broker. C library rdkafka will
// collect some messages queue first, waiting for queries.
func (c *LegacyConsumer) ConsumeStart(partition int32, offset int64) error {
	if C.rd_kafka_consume_start(c.rkt, C.int32_t(partition), C.int64_t(offset)) != 0 {
		return errors.New("rd_kafka_consume_start failed: " + getLastErrorString())
	}
	return nil
}

// ConsumeStop stops polling messages from kafka broker.
func (c *LegacyConsumer) ConsumeStop(partition int32) {
	C.rd_kafka_consume_stop(c.rkt, C.int32_t(partition))
}

// PollBatch queries consumer for available messages. Function will return
// either enough of messages are collected or timeout reached.
// Caller is responsible for calling Putback of MessageContainer before the
// next call to PollBatch
func (c *LegacyConsumer) PollBatch(partition int32, timemoutMs int, mc *MessageContainer) []Message {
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
		msgs := mc.getMessage()
		events := make([]Message, count)
		for i := 0; i < int(count); i++ {
			events[i] = c.buildMessage(msgs[i])
		}
		return events
	}
	return nil
}

// buildMessage converts C kafka message to Go version.
func (c *LegacyConsumer) buildMessage(cmsg *C.rd_kafka_message_t) Message {

	msg := Message{}
	msg.Topic = &c.topic
	msg.Err = errorCode(cmsg.err)
	msg.Partition = int32(cmsg.partition)
	msg.Offset = int64(cmsg.offset)
	msg.Ts = GetMsgTimestamp(cmsg)
	if cmsg.err == 0 {
		if cmsg.payload != nil {
			msg.Value = C.GoBytes(unsafe.Pointer(cmsg.payload), C.int(cmsg.len))
		}
		if cmsg.key != nil {
			msg.Key = C.GoBytes(unsafe.Pointer(cmsg.key), C.int(cmsg.key_len))
		}
	}
	return msg
}

func convertRdkafkaConfig(conf map[string]string) (c *C.rd_kafka_conf_t, err error) {
	cConf := C.rd_kafka_conf_new()
	cErrstr := (*C.char)(C.malloc(C.size_t(defaultErrorStrSize)))
	for key, value := range conf {
		cKey := C.CString(key)
		cVal := C.CString(value)
		r := C.rd_kafka_conf_set(cConf, cKey, cVal, cErrstr, defaultErrorStrSize)
		C.free(unsafe.Pointer(cKey))
		C.free(unsafe.Pointer(cVal))
		if C.RD_KAFKA_CONF_OK != r {
			err = errors.New("rd_kafka_conf_set failed: " + C.GoString(cErrstr))
			break
		}
	}
	C.free(unsafe.Pointer(cErrstr))
	if err != nil {
		C.rd_kafka_conf_destroy(cConf)
	} else {
		c = cConf
	}
	return
}

// NewLegacyBatchConsumer creates a LegacyConsumer
func NewLegacyBatchConsumer(conf map[string]string, topic string) (*LegacyConsumer, error) {
	cConf, err := convertRdkafkaConfig(conf)
	if err != nil {
		return nil, err
	}
	c := &LegacyConsumer{
		topic: topic,
	}
	cErrstr := (*C.char)(C.malloc(C.size_t(defaultErrorStrSize)))
	defer C.free(unsafe.Pointer(cErrstr))

	c.rk = C.rd_kafka_new(C.RD_KAFKA_CONSUMER, cConf, cErrstr, defaultErrorStrSize)
	if c.rk == nil {
		return nil, errors.New("rd_kafka_new failed: " + C.GoString(cErrstr))
	}
	ctopic := C.CString(topic)
	c.rkt = C.rd_kafka_topic_new(c.rk, ctopic, nil)
	C.free(unsafe.Pointer(ctopic))
	if c.rkt == nil {
		return nil, errors.New("rd_kafka_topic_new failed: " + C.GoString(cErrstr))
	}

	return c, nil
}
