package cluster_test

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/confluentinc/confluent-kafka-go/kafka"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/cmd/e2e/testutil"
)

var (
	_brokerPort = 9092
	_brokers    = fmt.Sprintf("127.0.0.1:%d", _brokerPort)
	_topic      = "test-cluster"
	_table      = "tbl_cluster_test"
	_gpssPorts  = []int{5010, 5020, 5030}
)

var _ = Describe("cluster test", func() {
	BeforeEach(func() {
		testutil.TruncateTopic(_brokers, _topic, []int32{0})
		testutil.AssertQueryRuns(_testDB, fmt.Sprintf("DROP TABLE IF EXISTS %s;", _table))
		testutil.AssertQueryRuns(_testDB, fmt.Sprintf("CREATE TABLE %s(c1 TEXT);", _table))
		testutil.DropKafkaHistoryTables(_testDB)
	})
	It("kafka simple job test", func() {
		var (
			numLines = 10
			messages = make([]string, numLines)
			err      error
			flags    = testutil.EmptyFlag()
			output   []byte
			caseName = "end2end_cluster_kafka_simple"
		)
		for i := 0; i < numLines; i++ {
			messages[i] = fmt.Sprintf("m-%d", i)
		}
		testutil.WriteToTopic(messages, _brokers, _topic, 0, 0, false)

		configFile := testutil.GetTestDataPath(fmt.Sprintf("%s.yml", caseName))

		flags = testutil.WithArgument(flags, configFile)
		flags = testutil.WithGpssPort(flags, fmt.Sprintf("%d", _gpssPorts[0]))
		output, err = testutil.RunCliSubmit(suiteContext, flags)
		log.Print(string(output))
		Expect(err).NotTo(HaveOccurred())

		flags = testutil.EmptyFlag()
		flags = testutil.WithArgument(flags, caseName)
		flags = testutil.WithQeof(flags)
		flags = testutil.WithGpssPort(flags, fmt.Sprintf("%d", _gpssPorts[0]))
		output, err = testutil.RunCliStart(suiteContext, flags)
		log.Print(string(output))
		Expect(err).NotTo(HaveOccurred())

		flags = testutil.EmptyFlag()
		flags = testutil.WithGpssPort(flags, fmt.Sprintf("%d", _gpssPorts[0]))
		flags = testutil.WithArgument(flags, caseName)
		output, err = testutil.RunCliWait(suiteContext, flags)
		log.Print(string(output))
		Expect(err).NotTo(HaveOccurred())

		rows := make([]struct {
			C1 interface{}
		}, 0)
		err = _testDB.Select(&rows, fmt.Sprintf("SELECT * from %s order by c1;", _table))
		Expect(err).To(BeNil())
		Expect(len(rows)).To(Equal(numLines))
		for i, row := range rows {
			Expect(row.C1).To(Equal(fmt.Sprintf("m-%d", i)))
		}
	})

	It("kafka simple job fail-over test, kill coordinator", func() {
		var (
			numLines = 10
			messages = make([]string, numLines)
			err      error
			flags    = testutil.EmptyFlag()
			output   []byte
			caseName = "end2end_cluster_kafka_simple"
		)
		for i := 0; i < numLines; i++ {
			messages[i] = fmt.Sprintf("m-%d", i)
		}
		configFile := testutil.GetTestDataPath(fmt.Sprintf("%s.yml", caseName))

		flags = testutil.WithArgument(flags, configFile)
		flags = testutil.WithGpssPort(flags, fmt.Sprintf("%d", _gpssPorts[0]))
		output, err = testutil.RunCliSubmit(suiteContext, flags)
		log.Print(string(output))
		Expect(err).NotTo(HaveOccurred())

		// stop instance 0 (which is coordinator now)
		_instances[0].Stop()
		testutil.WriteToTopic(messages, _brokers, _topic, 0, 0, false)

		flags = testutil.EmptyFlag()
		flags = testutil.WithArgument(flags, caseName)
		flags = testutil.WithQeof(flags)
		flags = testutil.WithGpssPort(flags, fmt.Sprintf("%d", _gpssPorts[1]))
		output, err = testutil.RunCliStart(suiteContext, flags)
		log.Print(string(output))
		Expect(err).NotTo(HaveOccurred())

		flags = testutil.EmptyFlag()
		flags = testutil.WithGpssPort(flags, fmt.Sprintf("%d", _gpssPorts[1]))
		flags = testutil.WithArgument(flags, caseName)
		output, err = testutil.RunCliWait(suiteContext, flags)
		log.Print(string(output))
		Expect(err).NotTo(HaveOccurred())

		rows := make([]struct {
			C1 interface{}
		}, 0)
		err = _testDB.Select(&rows, fmt.Sprintf("SELECT * from %s order by c1;", _table))
		Expect(err).To(BeNil())
		Expect(len(rows)).To(Equal(numLines))
		for i, row := range rows {
			Expect(row.C1).To(Equal(fmt.Sprintf("m-%d", i)))
		}
	})

	It("kafka simple job fail-over test, kill coordinator during running", func() {
		var (
			numLines = 10
			messages = make([]string, 0)
			err      error
			flags    = testutil.EmptyFlag()
			output   []byte
			caseName = "end2end_cluster_kafka_simple"
		)
		for i := 0; i < numLines/2; i++ {
			messages = append(messages, fmt.Sprintf("m-%d", i))
		}
		configFile := testutil.GetTestDataPath(fmt.Sprintf("%s.yml", caseName))

		flags = testutil.WithArgument(flags, configFile)
		flags = testutil.WithGpssPort(flags, fmt.Sprintf("%d", _gpssPorts[0]))
		output, err = testutil.RunCliSubmit(suiteContext, flags)
		log.Print(string(output))
		Expect(err).NotTo(HaveOccurred())
		flags = testutil.EmptyFlag()
		flags = testutil.WithArgument(flags, caseName)
		flags = testutil.WithGpssPort(flags, fmt.Sprintf("%d", _gpssPorts[1]))
		output, err = testutil.RunCliStart(suiteContext, flags)
		log.Print(string(output))
		Expect(err).NotTo(HaveOccurred())

		testutil.WriteToTopic(messages, _brokers, _topic, 0, kafka.OffsetEnd, false)

		// 2 minutes should be enough to wait fail over finished
		failOverCtx, failOverCancel := context.WithTimeout(suiteContext, 2*time.Minute)
		defer failOverCancel()
		failOverFinished, err := waitFailOver(failOverCtx, caseName)
		Expect(err).NotTo(HaveOccurred())

		// stop instance 0 (which is coordinator now)
		_instances[0].Stop()

		// wait until job fail-over to another instance
		log.Print("wait until job fail-over finished...")
		<-failOverFinished
		log.Print("job fail-over finished...")

		// produce some messages
		messages = make([]string, 0)
		for i := numLines / 2; i < numLines; i++ {
			messages = append(messages, fmt.Sprintf("m-%d", i))
		}
		testutil.WriteToTopic(messages, _brokers, _topic, 0, kafka.OffsetEnd, false)

		// all data should be inserted in 2 seconds...
		<-time.After(2 * time.Second)
		rows := make([]struct {
			C1 interface{}
		}, 0)
		err = _testDB.Select(&rows, fmt.Sprintf("SELECT * from %s order by c1;", _table))
		Expect(err).To(BeNil())
		Expect(len(rows)).To(Equal(numLines))
		for i, row := range rows {
			Expect(row.C1).To(Equal(fmt.Sprintf("m-%d", i)))
		}
	})

	It("kafka simple job fail-over test, kill worker during running", func() {
		var (
			numLines = 10
			messages = make([]string, 0)
			err      error
			flags    = testutil.EmptyFlag()
			output   []byte
			caseName = "end2end_cluster_kafka_simple"
		)
		for i := 0; i < numLines/2; i++ {
			messages = append(messages, fmt.Sprintf("m-%d", i))
		}
		configFile := testutil.GetTestDataPath(fmt.Sprintf("%s.yml", caseName))

		flags = testutil.WithArgument(flags, configFile)
		flags = testutil.WithGpssPort(flags, fmt.Sprintf("%d", _gpssPorts[0]))
		output, err = testutil.RunCliSubmit(suiteContext, flags)
		log.Print(string(output))
		Expect(err).NotTo(HaveOccurred())
		flags = testutil.EmptyFlag()
		flags = testutil.WithArgument(flags, caseName)
		flags = testutil.WithGpssPort(flags, fmt.Sprintf("%d", _gpssPorts[1]))
		output, err = testutil.RunCliStart(suiteContext, flags)
		log.Print(string(output))
		Expect(err).NotTo(HaveOccurred())

		testutil.WriteToTopic(messages, _brokers, _topic, 0, kafka.OffsetEnd, false)

		// 2 minutes should be enough to wait fail over finished
		failOverCtx, failOverCancel := context.WithTimeout(suiteContext, 2*time.Minute)
		defer failOverCancel()
		failOverFinished, err := waitFailOver(failOverCtx, caseName)
		Expect(err).NotTo(HaveOccurred())

		instance, err := queryCurrentRunningInstance(suiteContext, caseName)
		Expect(err).NotTo(HaveOccurred())
		instance.Stop()

		// wait until job fail-over to another instance
		log.Print("wait until job fail-over finished...")
		<-failOverFinished
		log.Print("job fail-over finished...")

		// produce some messages
		messages = make([]string, 0)
		for i := numLines / 2; i < numLines; i++ {
			messages = append(messages, fmt.Sprintf("m-%d", i))
		}
		testutil.WriteToTopic(messages, _brokers, _topic, 0, kafka.OffsetEnd, false)

		// all data should be inserted in 2 seconds...
		<-time.After(2 * time.Second)
		rows := make([]struct {
			C1 interface{}
		}, 0)
		err = _testDB.Select(&rows, fmt.Sprintf("SELECT * from %s order by c1;", _table))
		Expect(err).To(BeNil())
		Expect(len(rows)).To(Equal(numLines))
		for i, row := range rows {
			Expect(row.C1).To(Equal(fmt.Sprintf("m-%d", i)))
		}
	})
})
