package rabbitmq_test

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"testing"
	"time"

	"github.com/pivotal/gp-stream-server/common/jobconfig/rabbitmqconfig"
	amqp "github.com/rabbitmq/amqp091-go"
	"github.com/rabbitmq/rabbitmq-stream-go-client/pkg/stream"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/cmd"
	"github.com/pivotal/gp-stream-server/cmd/e2e/testutil"
	"github.com/pivotal/gp-stream-server/utils/db"
)

var (
	suiteContext, suiteCancelFunc = context.WithTimeout(context.Background(), 30*time.Minute)
	amqpConnection                *amqp.Connection
	streamEnvironment             *stream.Environment
	tlsConnection                 *amqp.Connection
	streamTlsEnvironment          *stream.Environment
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
	amqpConnection = conn

	ca, caerr := os.ReadFile("/tmp/testca/cacert.pem")
	if caerr != nil {
		Fail("cacert is not found")
	}

	cert, certerr := tls.LoadX509KeyPair(
		"/tmp/client_gpadmin/cert.pem",
		"/tmp/client_gpadmin/key.pem")

	if certerr != nil {
		Fail("cert or key is not found")
	}

	rootCAs := x509.NewCertPool()
	rootCAs.AppendCertsFromPEM(ca)

	tlsConf := &tls.Config{
		RootCAs:            rootCAs,
		Certificates:       []tls.Certificate{cert},
		ServerName:         "localhost",
		InsecureSkipVerify: true,
	}

	tslConn, tslErr := amqp.DialTLS_ExternalAuth("amqps://127.0.0.1:5671/vhost_gpss", tlsConf)
	Expect(tslErr).ShouldNot(HaveOccurred())
	tlsConnection = tslConn

	fmt.Println("amqp connect success")

	env, err := stream.NewEnvironment(
		stream.NewEnvironmentOptions().SetUris([]string{"rabbitmq-stream://gpadmin:changeme@localhost:5552/vhost_gpss"}))
	Expect(err).ShouldNot(HaveOccurred())
	streamEnvironment = env

	tlsEnv, tlsErr := stream.NewEnvironment(stream.NewEnvironmentOptions().
		SetUri("rabbitmq-stream+tls://localhost:5551/vhost_gpss").
		IsTLS(true).
		SetSaslConfiguration(stream.SaslConfigurationExternal).
		SetTLSConfig(tlsConf))
	Expect(tlsErr).ShouldNot(HaveOccurred())
	streamTlsEnvironment = tlsEnv

	fmt.Println("stream connect success")
	testDB = testutil.OpenTestDbConnection()
	var output <-chan string
	gpssCommand, output, err = testutil.StartDefaultGpssServer(suiteContext, testutil.EmptyFlag())
	go func() {
		for s := range output {
			fmt.Println(s)
		}
	}()
	Expect(err).NotTo(HaveOccurred())
})

var _ = AfterSuite(func() {
	if amqpConnection != nil {
		_ = amqpConnection.Close()
	}
	if tlsConnection != nil {
		_ = tlsConnection.Close()
	}
	if streamEnvironment != nil {
		_ = streamEnvironment.Close()
	}
	if streamTlsEnvironment != nil {
		_ = streamTlsEnvironment.Close()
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

// nolint
func fetchJobId(message string) string {
	reg := regexp.MustCompile("JobID: ([0-9a-fA-F]*)")
	if index := reg.FindStringIndex(message); index != nil {
		return message[index[0]+len(cmd.MessageJobIDPrefix) : index[1]]
	}
	return ""
}

// nolint
func submitJob(ctx context.Context, configFile, jobName string) string {
	flags := testutil.WithArgument(testutil.EmptyFlag(), configFile)
	if jobName != "" {
		flags = testutil.WithJobName(flags, jobName)
	}
	output, err := testutil.RunCliSubmit(ctx, flags)
	Expect(err).To(BeNil())
	return fetchJobId(string(output))
}

// nolint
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

func getHistoryTable(file string) (string, error) {
	config, err := os.ReadFile(file)
	if err != nil {
		return "", err
	}
	historyTableProvider, err := rabbitmqconfig.ParseConfig(config)
	if err != nil {
		return "", err
	}
	return historyTableProvider.NewDefaultHistoryTableProvider().GetHistoryTable(), nil
}

func getHistoryTables(file string) (map[string]string, error) {
	config, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	historyTableProvider, err := rabbitmqconfig.ParseConfig(config)
	if err != nil {
		return nil, err
	}
	return historyTableProvider.NewDefaultHistoryTableProvider().GetHistoryTables(), nil
}

func stopAllJobs(ctx context.Context) string {
	preFlag := testutil.EmptyFlag()
	preFlag = testutil.WithAll(preFlag)
	output, _ := testutil.RunCliStop(ctx, preFlag)
	return string(output)
}

func removeAllJobs(ctx context.Context) string {
	preFlag := testutil.EmptyFlag()
	preFlag = testutil.WithAll(preFlag)
	output, err := testutil.RunCliRemove(ctx, preFlag)
	Expect(err).To(BeNil())
	return string(output)
}
