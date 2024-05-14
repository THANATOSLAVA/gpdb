package plugin_test

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path"
	"testing"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
	"github.com/rabbitmq/rabbitmq-stream-go-client/pkg/stream"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/cmd/e2e/testutil"
	"github.com/pivotal/gp-stream-server/utils/db"
)

var (
	suiteContext, suiteCancelFunc = context.WithTimeout(context.Background(), 30*time.Minute)
	gpssCommand                   *exec.Cmd
	testDB                        db.GPDBConnection
	amqpConnection                *amqp.Connection
	streamEnvironment             *stream.Environment
)

func TestPlugin(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Plugin Suite")
}

var _ = BeforeSuite(func() {
	var err error
	testDB = testutil.OpenTestDbConnection()

	gpsssrc, ok := os.LookupEnv("GPSS_SRC_PATH")
	if !ok {
		panic("GPSS_SRC_PATH environment variable not set")
	}
	err = testutil.CopyFile(path.Join(gpsssrc, "simple-transformer.so"), "/tmp/simple-transformer.so")
	Expect(err).NotTo(HaveOccurred())

	if testutil.SupportRabbitMQ() {
		conn, err := amqp.Dial("amqp://gpadmin:changeme@localhost:5672/vhost_gpss")
		Expect(err).ShouldNot(HaveOccurred())
		amqpConnection = conn

		fmt.Println("amqp connect success")

		env, err := stream.NewEnvironment(
			stream.NewEnvironmentOptions().SetUris([]string{"rabbitmq-stream://gpadmin:changeme@localhost:5552/vhost_gpss"}))
		Expect(err).ShouldNot(HaveOccurred())
		streamEnvironment = env
	}
})

var _ = AfterSuite(func() {
	testDB.Close()
	suiteCancelFunc()
	os.Remove("/tmp/simple-transformer.so")
	if amqpConnection != nil {
		_ = amqpConnection.Close()
	}
	if streamEnvironment != nil {
		_ = streamEnvironment.Close()
	}
})

var _ = BeforeEach(func() {
	fmt.Println(time.Now(), "Test started:", CurrentGinkgoTestDescription().TestText)
})

var _ = AfterEach(func() {
	fmt.Println(time.Now(), "Test finished:", CurrentGinkgoTestDescription().TestText)
})
