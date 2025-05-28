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

func RabbitMQCreateSuperStream(env *stream.Environment, superStream string, partitions int) error {
	var (
		options = stream.NewPartitionsOptions(partitions)
		err     error
	)
	options.SetMaxLengthBytes(stream.ByteCapacity{}.GB(3))
	if err = env.DeclareSuperStream(superStream, options); err != nil {
		gpss.Glogger.Errorf("error declare rabbitmq super stream,error: %v", err)
		return err
	}
	return nil
}

func RabbitMQDeleteSuperStream(env *stream.Environment, superStream string) error {
	var err error
	if err = env.DeleteSuperStream(superStream); err != nil {
		gpss.Glogger.Errorf("error delete rabbitmq super stream,error: %v", err)
		return err
	}
	return nil
}

type MessageIdModuleRoutingStrategy struct {
}

func (a MessageIdModuleRoutingStrategy) Route(message message.StreamMessage, partitions []string) ([]string, error) {
	id := message.GetMessageProperties().MessageID
	index := id.(int)
	index %= len(partitions)
	return []string{partitions[index]}, nil
}

func (a MessageIdModuleRoutingStrategy) SetRouteParameters(superStream string, queryRoute func(superStream string, routingKey string) ([]string, error)) {
}

func handleSuperStreamPublishConfirm(confirms <-chan stream.PartitionPublishConfirm, target int, ch chan struct{}) {
	var confirmed_messages = 0
	var count_round = 0

	for superStreamPublishConfirm := range confirms {
		fmt.Printf("count_round:%d, partition %s\n  ", count_round, superStreamPublishConfirm.Partition)
		count_round += 1
		for _, confirm := range superStreamPublishConfirm.ConfirmationStatus {
			if confirm.IsConfirmed() {
				confirmed_messages += 1
			} else {
				// here you should store the message in another list and try again
				// like unConfirmed.append(msg...) messages ...
				// In this example we won't handle it to leave it simple
				// the messages can't be stored for different reasons ( see the ConfirmationStatus for more details)
				fmt.Printf("Message %s failed to be stored in partition %s\n", confirm.GetMessage().GetData(),
					superStreamPublishConfirm.Partition)
			}
		}
		if confirmed_messages >= target {
			fmt.Printf("Confirmed messages %d, target messages %d\n", confirmed_messages, target)
			ch <- struct{}{}
			return
		}
	}
}

func RabbitMQProduceCSVToSuperStream(env *stream.Environment, superStream string, count int) error {
	var (
		producer *stream.SuperStreamProducer
		routing  = MessageIdModuleRoutingStrategy{}
		options  = stream.NewSuperStreamProducerOptions(routing)
		err      error
	)
	options.SetClientProvidedName("gpss-e2e-super-stream-producer")

	// Create a superStreamProducer
	if producer, err = env.NewSuperStreamProducer(superStream, options); err != nil {
		return err
	}
	defer producer.Close()
	ch := make(chan struct{})
	//optional publish confirmation channel
	chPublishConfirm := producer.NotifyPublishConfirmation(1)
	go handleSuperStreamPublishConfirm(chPublishConfirm, count, ch)
	// Publish messages
	for i := 0; i < count; i++ {
		body := fmt.Sprintf("%d,name-%d,010-01010d-%d", i, i, i)
		msg := samqp.NewMessage([]byte(body))
		msg.Properties = &samqp.MessageProperties{
			MessageID: i,
		}
		if err = producer.Send(msg); err != nil {
			return err
		}
	}
	<-ch

	return nil
}

func RabbitMQProduceJsonToSuperStream(env *stream.Environment, superStream string, count int, start int) error {
	var (
		producer *stream.SuperStreamProducer
		routing  = MessageIdModuleRoutingStrategy{}
		options  = stream.NewSuperStreamProducerOptions(routing)
		err      error
	)
	options.SetClientProvidedName("gpss-e2e-super-stream-producer")

	// Create a superStreamProducer
	if producer, err = env.NewSuperStreamProducer(superStream, options); err != nil {
		return err
	}
	defer producer.Close()
	ch := make(chan struct{})
	//optional publish confirmation channel
	chPublishConfirm := producer.NotifyPublishConfirmation(1)
	go handleSuperStreamPublishConfirm(chPublishConfirm, count, ch)
	for i := start; i < count+start; i++ {
		body := fmt.Sprintf(`{"name": "item-%d", "age": %d}`, i, i)
		message := samqp.NewMessage([]byte(body))
		message.Properties = &samqp.MessageProperties{
			MessageID: i,
		}
		if err = producer.Send(message); err != nil {
			return err
		}
	}
	<-ch

	return nil
}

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

func handlePublishConfirm(confirms stream.ChannelPublishConfirm, target int, finish chan struct{}) {
	var confirmed_messages = 0
	var count_round = 0
	for confirmed := range confirms {
		fmt.Printf("confirmed := range confirms:%d round \n  ", count_round)
		count_round += 1
		for _, msg := range confirmed {
			if msg.IsConfirmed() {
				confirmed_messages += 1
			} else {
				fmt.Printf("message %s failed \n  ", msg.GetMessage().GetData())
			}
		}
		if confirmed_messages >= target {
			fmt.Printf("Confirmed messages %d, target messages %d\n", confirmed_messages, target)
			finish <- struct{}{}
			return
		}
	}
}

func RabbitMQProduceCSVToStream(env *stream.Environment, streamName string, count int) error {
	producer, err := env.NewProducer(streamName, nil)
	if err != nil {
		return err
	}
	defer producer.Close()
	ch := make(chan struct{})
	//optional publish confirmation channel
	chPublishConfirm := producer.NotifyPublishConfirmation()
	go handlePublishConfirm(chPublishConfirm, count, ch)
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
	// Waiting for finish confirmation
	<-ch

	return nil
}

func RabbitMQProduceCSVToStreamWithGBK(env *stream.Environment, streamName string, count int) error {
	producer, err := env.NewProducer(streamName, nil)
	if err != nil {
		return err
	}
	defer producer.Close()
	ch := make(chan struct{})
	//optional publish confirmation channel
	chPublishConfirm := producer.NotifyPublishConfirmation()
	go handlePublishConfirm(chPublishConfirm, count, ch)
	for i := 0; i < count; i++ {
		var message message.StreamMessage
		body := fmt.Sprintf("%d,字段一-%d,字段二-%d", i, i, i)
		encodingMessage, _ := Utf8ToGbk([]byte(body))
		message = samqp.NewMessage([]byte(encodingMessage))
		err = producer.Send(message)
		if err != nil {
			gpss.Glogger.Errorf("error publish csv to stream,error:%v", err)
			return err
		}
	}
	<-ch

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

// RabbitMQCommitOffsetForStream commits offset for a stream
func RabbitMQCommitOffsetForStream(env *stream.Environment, consumerName string, streamName string, offset int64) error {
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

// RabbitMQCommitOffsetsForSuperStream commits offset for all partitions of a super stream
func RabbitMQCommitOffsetsForSuperStream(env *stream.Environment, consumerName string, superStreamName string, offset int64) error {
	var (
		partitions []string
		err        error
	)
	if partitions, err = env.QueryPartitions(superStreamName); err != nil {
		return err
	}
	for _, partition := range partitions {
		if err = RabbitMQCommitOffsetForStream(env, consumerName, partition, offset); err != nil {
			return err
		}
	}
	return nil
}
