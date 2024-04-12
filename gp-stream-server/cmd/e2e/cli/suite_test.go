package cli_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os/exec"
	"testing"
	"time"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/cmd/e2e/testutil"
	"github.com/pivotal/gp-stream-server/common/jobconfig"
	"github.com/pivotal/gp-stream-server/utils/db"
)

var (
	suiteContext, suiteCancelFunc = context.WithTimeout(context.Background(), 30*time.Minute)
	gpssCommand                   *exec.Cmd
	testDB                        db.GPDBConnection
)

var T *testing.T

func TestEndToEnd(t *testing.T) {
	T = t
	RegisterFailHandler(Fail)
	RunSpecs(t, "Commands Suite")
}

var _ = BeforeSuite(func() {
	configFiles := map[string]int{
		"simple_correct_1.yml":       1,
		"simple_correct_2.yml":       1,
		"simple_correct_2_parts.yml": 2,
	}

	for configFilePath, nPartition := range configFiles {
		configFile := testutil.GetTestDataPath(configFilePath)
		config, err := jobconfig.ParseConfig(configFile)
		Expect(err).NotTo(HaveOccurred())
		testutil.CreateTopic(config.ForeignSourceKafka.Source.Topic, nPartition, config.ForeignSourceKafka.Source.Brokers)
	}

	testDB = testutil.OpenTestDbConnection()

	var output <-chan string
	var err error
	gpssCommand, output, err = testutil.StartDefaultGpssServer(suiteContext, testutil.EmptyFlag())
	Expect(err).NotTo(HaveOccurred())
	// ignore the output, TODO should use another func StartGpssServerWithoutOutput
	go func() {
		for range output {
		}
	}()
})

var _ = AfterSuite(func() {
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

func NewJobName() string {
	buffer := make([]byte, 8)
	n, err := rand.Read(buffer)
	if n != 8 || err != nil {
		panic("Can't generate ID")
	}
	return hex.EncodeToString(buffer)
}

func removeJob(ctx context.Context, jobId string) string {
	output, err := testutil.RunCliRemove(ctx,
		testutil.WithArgument(testutil.EmptyFlag(), jobId))
	Expect(err).To(BeNil(), string(output))
	return string(output)
}

func submitJob(ctx context.Context, configFile, jobName string) string {
	flags := testutil.WithArgument(testutil.EmptyFlag(), configFile)
	if jobName != "" {
		flags = testutil.WithJobName(flags, jobName)
	}
	output, err := testutil.RunCliSubmit(ctx, flags)
	Expect(err).To(BeNil(), string(output))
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
