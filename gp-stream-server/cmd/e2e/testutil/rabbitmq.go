package testutil

import (
	"context"
	"fmt"

	gpss "github.com/pivotal/gp-stream-server"
	amqp "github.com/rabbitmq/amqp091-go"
	samqp "github.com/rabbitmq/rabbitmq-stream-go-client/pkg/amqp"
	"github.com/rabbitmq/rabbitmq-stream-go-client/pkg/message"
	"github.com/rabbitmq/rabbitmq-stream-go-client/pkg/stream"
)

func RabbitMQCreateStream(env *stream.Environment, streamName string) error {
	err := env.DeclareStream(streamName, stream.NewStreamOptions())
	if err != nil {
		gpss.Glogger.Errorf("error declare rabbitmq stream,error:%v", err)
	}
	return nil
}

func RabbitMQDeleteStream(env *stream.Environment, streamName string) error {
	err := env.DeleteStream(streamName)
	if err != nil {
		gpss.Glogger.Errorf("error delete rabbitmq stream,error:%v", err)
	}
	return nil
}

func RabbitMQProduceCSVToStream(env *stream.Environment, streamName string, count int) error {
	producer, err := env.NewProducer(streamName, nil)
	if err != nil {
		return err
	}
	for i := 0; i < count; i++ {
		var message message.StreamMessage
		body := fmt.Sprintf("%d,name-%d,010-01010d-%d", i, i, i)
		message = samqp.NewMessage([]byte(body))
		err = producer.Send(message)
		if err != nil {
			gpss.Glogger.Errorf("error publish csv to stream,error:%v", err)
			return err
		}
	}
	producer.FlushUnConfirmedMessages()
	return nil
}

func RabbitMQProduceCSVToStreamWithGBK(env *stream.Environment, streamName string, count int) error {
	producer, err := env.NewProducer(streamName, nil)
	if err != nil {
		return err
	}
	for i := 0; i < count; i++ {
		var message message.StreamMessage
		body := fmt.Sprintf("%d,字段一-%d,字段二-%d", i, i, i)
		encoding_message, _ := Utf8ToGbk([]byte(body))
		message = samqp.NewMessage([]byte(encoding_message))
		err = producer.Send(message)
		if err != nil {
			gpss.Glogger.Errorf("error publish csv to stream,error:%v", err)
			return err
		}
	}
	return nil
}

func RabbitMQQueryStreamOffset(url string, streamName string, consumerName string) (int64, error) {
	env, err := rabbitMQCreateStreamEnv(url)
	if err != nil {
		return 0, err
	}
	defer env.Close()
	return env.QueryOffset(consumerName, streamName)
}

func rabbitMQCreateStreamEnv(url string) (*stream.Environment, error) {
	addresses := []string{url}
	env, err := stream.NewEnvironment(
		stream.NewEnvironmentOptions().SetUris(addresses))
	if err != nil {
		gpss.Glogger.Errorf("error connect to rabbitmq stream,error:%v", err)
		return nil, err
	}
	return env, nil
}

func RabbitMQCreateQueue(connection *amqp.Connection, queueName string) error {
	ch, err := connection.Channel()
	if err != nil {
		gpss.Glogger.Errorf("error create rabbitmq amqp channel,error:%v", err)
		return err
	}
	defer ch.Close()
	_, err = ch.QueueDeclare(
		queueName, // name
		true,      // durable
		false,     // delete when unused
		false,     // exclusive
		false,     // no-wait
		nil,       // arguments
	)
	if err != nil {
		gpss.Glogger.Errorf("error create rabbitmq queue,error:%v", err)
		return err
	}
	return nil
}

func RabbitMQDeleteQueue(connection *amqp.Connection, queueName string) error {
	ch, err := connection.Channel()
	if err != nil {
		gpss.Glogger.Errorf("error create rabbitmq amqp channel,error:%v", err)
		return err
	}
	defer ch.Close()
	_, err = ch.QueueDelete(queueName, false, false, false)
	if err != nil {
		gpss.Glogger.Errorf("error delete rabbitmq queue,error:%v", err)
		return err
	}
	return nil
}

func RabbitMQProduceCSVToQueue(connection *amqp.Connection, queueName string, count int) error {
	ch, err := connection.Channel()
	if err != nil {
		gpss.Glogger.Errorf("error create rabbitmq amqp channel,error:%v", err)
		return err
	}
	defer ch.Close()

	for i := 0; i < count; i++ {
		body := fmt.Sprintf("%d,name-%d,010-01010d-%d", i, i, i)
		err = ch.PublishWithContext(
			context.Background(),
			"",        // exchange
			queueName, // routing key
			false,     // mandatory
			false,     // immediate
			amqp.Publishing{
				ContentType: "text/csv",
				Body:        []byte(body),
			})
		if err != nil {
			gpss.Glogger.Errorf("error publish csv to queue,error:%v", err)
			return err
		}
	}
	return nil
}

func RabbitMQCommitOffset(env *stream.Environment, consumerName string, streamName string, offset int64) error {
	handleMessages := func(consumerContext stream.ConsumerContext, message *samqp.Message) {
	}
	options := stream.NewConsumerOptions().SetConsumerName(consumerName).SetOffset(stream.OffsetSpecification{}.Offset(offset)).
		SetManualCommit()
	consumer, err := env.NewConsumer(streamName, handleMessages, options)
	if err != nil {
		return err
	}
	return consumer.StoreCustomOffset(offset)
}
