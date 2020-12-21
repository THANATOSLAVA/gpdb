package rdkafka

import (
	"errors"
	"unsafe"
)

/*
#include <librdkafka/rdkafka.h>
#include <stdlib.h>

*/
// #cgo pkg-config: rdkafka
import "C"

type Producer struct {
	rk    *C.rd_kafka_t
	rkt   *C.rd_kafka_topic_t
	topic string
}

func NewProducer(brokers string, topic string, transactionid string) (*Producer, error) {
	p := &Producer{
		topic: topic,
	}
	cErrstr := (*C.char)(C.malloc(C.size_t(defaultErrorStrSize)))
	defer C.free(unsafe.Pointer(cErrstr))

	confmap := map[string]string{
		"bootstrap.servers": brokers,
	}
	if transactionid != "" {
		confmap["transactional.id"] = transactionid
	}
	conf, err := convertRdkafkConfig(confmap)
	if err != nil {
		return nil, err
	}

	p.rk = C.rd_kafka_new(C.RD_KAFKA_PRODUCER, conf, cErrstr, defaultErrorStrSize)
	if p.rk == nil {
		return nil, errors.New("rd_kafka_new failed: " + C.GoString(cErrstr))
	}

	ctopic := C.CString(topic)
	p.rkt = C.rd_kafka_topic_new(p.rk, ctopic, nil)
	C.free(unsafe.Pointer(ctopic))
	if p.rkt == nil {
		return nil, errors.New("rd_kafka_topic_new failed: " + C.GoString(cErrstr))
	}
	return p, nil
}

func (p *Producer) Close() error {
	if p.rkt != nil {
		C.rd_kafka_topic_destroy(p.rkt)
	}
	C.rd_kafka_destroy(p.rk)
	return nil
}

func (p *Producer) BeginTransaction() error {
	rderr := C.rd_kafka_init_transactions(p.rk, -1)
	if rderr != nil {
		return errors.New(C.GoString(C.rd_kafka_error_string(rderr)))
	}

	rderr = C.rd_kafka_begin_transaction(p.rk)
	if rderr != nil {
		return errors.New(C.GoString(C.rd_kafka_error_string(rderr)))
	}

	return nil
}

func (p *Producer) CommitTransaction() error {
	rderr := C.rd_kafka_commit_transaction(p.rk, -1)
	if rderr != nil {
		return errors.New(C.GoString(C.rd_kafka_error_string(rderr)))
	}
	return nil
}

func (p *Producer) AbortTransaction() error {
	rderr := C.rd_kafka_abort_transaction(p.rk, -1)
	if rderr != nil {
		return errors.New(C.GoString(C.rd_kafka_error_string(rderr)))
	}
	return nil
}

func (p *Producer) Produce(key, value []byte, partition int32) error {
	var ckey, cvalue unsafe.Pointer
	if len(key) > 0 {
		ckey = C.CBytes(key)
		defer C.free(ckey)
	}
	if len(value) > 0 {
		cvalue = C.CBytes(value)
		defer C.free(cvalue)
	}

	C.rd_kafka_produce(p.rkt, C.int32_t(partition),
		C.RD_KAFKA_MSG_F_COPY, cvalue, C.uint64_t(len(value)), ckey, C.uint64_t(len(key)), nil)
	code := C.rd_kafka_last_error()
	if code != 0 {
		return errors.New(C.GoString(C.rd_kafka_err2str(code)))
	}
	C.rd_kafka_poll(p.rk, 0)
	return nil
}

func (p *Producer) Flush() {
	rkq := C.rd_kafka_queue_get_main(p.rk)
	for C.rd_kafka_outq_len(p.rk) > 0 {
		ev := C.rd_kafka_queue_poll(rkq, 100)
		if ev != nil {
			C.rd_kafka_event_destroy(ev)
		}
	}
	C.rd_kafka_queue_destroy(rkq)
}
