package rabbitmq_test

import (
	"context"
	"fmt"
	"os/exec"
	"regexp"
	"testing"
	"time"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/cmd"
	"github.com/pivotal/gp-stream-server/cmd/e2e/testutil"
	"github.com/pivotal/gp-stream-server/utils/db"
	"github.com/pkg/errors"
	amqp "github.com/rabbitmq/amqp091-go"
)

var (
	suiteContext, suiteCancelFunc = context.WithTimeout(context.Background(), 30*time.Minute)
	rabbitmqCon                   *amqp.Connection
	gpssCommand                   *exec.Cmd
	testDB                        db.GPDBConnection
)

func TestRabbitmq(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Rabbitmq Suite")
}

var _ = BeforeSuite(func() {
	var err error
	conn, err := amqp.Dial("amqp://gpadmin:changeme@localhost:5672/vhost_gpss")
	Expect(err).ShouldNot(HaveOccurred())
	rabbitmqCon = conn

	testDB = testutil.OpenTestDbConnection()
	var output <-chan string
	gpssCommand, output, err = testutil.StartDefaultGpssServer(suiteContext, testutil.EmptyFlag())
	Expect(err).NotTo(HaveOccurred())
	// ignore the output, TODO should use another func StartGpssServerWithoutOutput
	go func() {
		for range output {
		}
	}()
})

var _ = AfterSuite(func() {
	if rabbitmqCon != nil {
		_ = rabbitmqCon.Close()
	}
	testutil.ShutdownGpssAndSaveCoverageProfile(gpssCommand)
	testDB.Close()
	suiteCancelFunc()
})

var _ = BeforeEach(func() {
	fmt.Println(time.Now(), "Test started:", CurrentGinkgoTestDescription().TestText)
})

var _ = AfterEach(func() {
	fmt.Println(time.Now(), "Test finished:", CurrentGinkgoTestDescription().TestText)
})

type RabbitMQClient struct {
	conn    *amqp.Connection
	channel *amqp.Channel
	queue   amqp.Queue
}

func NewRabbitMQClient(conn *amqp.Connection, queueName string) (*RabbitMQClient, error) {
	if conn == nil {
		return nil, errors.New("rabbitmq connection is uninitialized")
	}

	channel, err := rabbitmqCon.Channel()
	if err != nil {
		return nil, err
	}

	queue, err := channel.QueueDeclare(
		queueName, // name
		true,      // durable
		false,     // delete when unused
		false,     // exclusive
		false,     // no-wait
		nil,       // arguments
	)
	if err != nil {
		return nil, err
	}

	_, err = channel.QueuePurge(queue.Name, false)
	if err != nil {
		return nil, err
	}

	return &RabbitMQClient{
		conn:    conn,
		channel: channel,
		queue:   queue,
	}, nil
}

func (r *RabbitMQClient) Publish(message string) error {
	return r.channel.Publish(
		"",
		r.queue.Name,
		false,
		false,
		amqp.Publishing{
			ContentType: "text/plain",
			Body:        []byte(message),
		},
	)
}

func (r *RabbitMQClient) Close() error {
	if r.channel != nil {
		return r.channel.Close()
	}
	return nil
}

func fetchJobId(message string) string {
	reg := regexp.MustCompile("JobID: ([0-9a-fA-F]*)")
	if index := reg.FindStringIndex(message); index != nil {
		return message[index[0]+len(cmd.MessageJobIDPrefix) : index[1]]
	}
	return ""
}

func submitJob(ctx context.Context, configFile, jobName string) string {
	flags := testutil.WithArgument(testutil.EmptyFlag(), configFile)
	if jobName != "" {
		flags = testutil.WithJobName(flags, jobName)
	}
	output, err := testutil.RunCliSubmit(ctx, flags)
	Expect(err).To(BeNil())
	return fetchJobId(string(output))
}

func startJob(ctx context.Context, jobId string, quitAtEOF bool, skipExplain bool) string {
	preFlag := testutil.EmptyFlag()
	if quitAtEOF {
		preFlag = testutil.WithQeof(preFlag)
	}
	if skipExplain {
		preFlag = testutil.WithSkipExplain(preFlag)
	}
	output, err := testutil.RunCliStart(ctx, testutil.WithArgument(preFlag, jobId))
	Expect(err).To(BeNil())
	return string(output)
}
