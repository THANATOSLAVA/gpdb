package cluster_test

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/confluentinc/confluent-kafka-go/kafka"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/cluster"
	"github.com/pivotal/gp-stream-server/cmd/e2e/testutil"
	v3 "go.etcd.io/etcd/client/v3"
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
	It("kafka simple file job test checking error messages", func() {
		var (
			err      error
			flags    = testutil.EmptyFlag()
			output   []byte
			caseName = "simple_correct_file_for_distributed_gpss"
		)

		_, err = _testDB.Exec("DROP TABLE IF EXISTS tbl_1_column_int")
		Expect(err).To(BeNil())
		_, err = _testDB.Exec("CREATE TABLE tbl_1_column_int(c1 int)")
		Expect(err).To(BeNil())
		os.Remove("/tmp/data.csv")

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
		time.Sleep(5 * time.Second)

		flags = testutil.EmptyFlag()
		flags = testutil.WithGpssPort(flags, fmt.Sprintf("%d", _gpssPorts[0]))
		flags = testutil.WithArgument(flags, caseName)
		output, err = testutil.RunCliStatus(suiteContext, flags)
		log.Print(string(output))
		Expect(string(output)).To(ContainSubstring("File not found: /tmp/data.csv"))
		Expect(err).NotTo(HaveOccurred())

		numLines := 1000
		messages := make([]string, numLines)
		for i := 0; i < numLines; i++ {
			messages[i] = fmt.Sprintf("abc%d", i)
		}
		testutil.WriteDataToFile("/tmp/data.csv", messages)
		flags = testutil.EmptyFlag()
		flags = testutil.WithGpssPort(flags, fmt.Sprintf("%d", _gpssPorts[0]))
		flags = testutil.WithArgument(flags, caseName)
		output, _ = testutil.RunCliWait(suiteContext, flags)
		log.Print(string(output))

		flags = testutil.EmptyFlag()
		flags = testutil.WithGpssPort(flags, fmt.Sprintf("%d", _gpssPorts[0]))
		flags = testutil.WithArgument(flags, caseName)
		output, err = testutil.RunCliStatus(suiteContext, flags)
		log.Print(string(output))
		Expect(string(output)).To(ContainSubstring("invalid input syntax for"))
		Expect(err).NotTo(HaveOccurred())
		// Make the correct input data
		messages = make([]string, numLines)
		for i := 0; i < numLines; i++ {
			messages[i] = fmt.Sprintf("%d", i)
		}
		testutil.WriteDataToFile("/tmp/data.csv", messages)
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
		output, _ = testutil.RunCliWait(suiteContext, flags)
		log.Print(string(output))
		flags = testutil.EmptyFlag()
		flags = testutil.WithGpssPort(flags, fmt.Sprintf("%d", _gpssPorts[0]))
		flags = testutil.WithArgument(flags, caseName)
		output, err = testutil.RunCliStatus(suiteContext, flags)
		log.Print(string(output))
		Expect(string(output)).To(ContainSubstring("job finished successfully"))
		Expect(err).NotTo(HaveOccurred())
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
		_ = _instances[0].Stop()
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
		_ = _instances[0].Stop()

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
		_ = instance.Stop()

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

	It("gpsscli list instance test", func() {
		var (
			err      error
			flags    = testutil.EmptyFlag()
			output   []byte
			caseName = "end2end_cluster_kafka_simple"
		)
		configFile := testutil.GetTestDataPath(fmt.Sprintf("%s.yml", caseName))

		flags = testutil.WithArgument(flags, configFile)
		flags = testutil.WithGpssPort(flags, fmt.Sprintf("%d", _gpssPorts[0]))
		output, err = testutil.RunCliSubmit(suiteContext, flags)
		log.Print(string(output))
		Expect(err).NotTo(HaveOccurred())

		type listInstanceItem struct {
			id          string
			clusterId   string
			host        string
			port        int32
			gpfdistPort int32
			clusterPort int32
			debugPort   int32
			role        string
			jobs        int
			age         string
		}

		parseListInstanceRows := func(rows []string) []listInstanceItem {
			var results []listInstanceItem
			for _, row := range rows {
				fields := strings.Fields(row)
				// ClusterId Id Host Port Role Jobs Age
				Expect(len(fields)).To(Equal(7))

				jobs, err := strconv.Atoi(fields[5])
				Expect(err).NotTo(HaveOccurred())

				var (
					port        int32
					gpfdistPort int32
					clusterPort int32
					debugPort   int32
				)
				ports := strings.Split(fields[3], ",")
				for _, p := range ports {
					i := strings.Index(p, "[")
					n, err := strconv.Atoi(p[:i])
					Expect(err).NotTo(HaveOccurred())
					switch p[i+1 : len(p)-1] {
					case "grpc":
						port = int32(n)
					case "gpfdist":
						gpfdistPort = int32(n)
					case "cluster":
						clusterPort = int32(n)
					case "debug":
						debugPort = int32(n)
					}
				}
				results = append(results, listInstanceItem{
					clusterId:   fields[0],
					id:          fields[1],
					host:        fields[2],
					port:        port,
					gpfdistPort: gpfdistPort,
					clusterPort: clusterPort,
					debugPort:   debugPort,
					role:        fields[4],
					jobs:        jobs,
					age:         fields[6],
				})
			}
			return results
		}

		compareInstances := func(actualInstances []listInstanceItem) {
			// find all instances from etcd
			gr, err := etcd.Get(suiteContext, _path.Instances(), v3.WithPrefix())
			Expect(err).NotTo(HaveOccurred())
			Expect(len(gr.Kvs)).To(Equal(len(actualInstances)))

			var expectInstances []cluster.InstanceEntity
			for _, kv := range gr.Kvs {
				var instance cluster.InstanceEntity
				err = json.Unmarshal(kv.Value, &instance)
				Expect(err).NotTo(HaveOccurred())
				expectInstances = append(expectInstances, instance)
			}

			// find coordinator from etcd
			coordinatorId, err := queryCoordinatorId(suiteContext)
			Expect(err).NotTo(HaveOccurred())

			// find job leases from etcd
			var jobCounts = map[string]int{}
			gr, err = etcd.Get(suiteContext, _path.JobLeases(), v3.WithPrefix())
			Expect(err).NotTo(HaveOccurred())
			for _, j := range gr.Kvs {
				jobCounts[string(j.Value)]++
			}

			for _, expect := range expectInstances {
				var (
					actual listInstanceItem
					found  = false
				)
				for _, actual = range actualInstances {
					if expect.Id[:8] == actual.id {
						found = true
						break
					}
				}
				Expect(found).To(BeTrue())
				Expect(actual.clusterId).To(Equal(_clusterId))
				Expect(actual.port).To(Equal(expect.Port))
				Expect(actual.gpfdistPort).To(Equal(expect.GpfdistPort))
				Expect(actual.clusterPort).To(Equal(expect.ClusterPort))
				Expect(actual.debugPort).To(Equal(expect.DebugPort))
				Expect(actual.host).To(Equal(expect.Host))
				if expect.Id == coordinatorId {
					Expect(actual.role).To(Equal("coordinator"))
				} else {
					Expect(actual.role).To(Equal("worker"))
				}
				Expect(actual.jobs).To(Equal(jobCounts[expect.Id]))
			}
		}

		// list instances, there should be 4 lines, including 1 header+3 instances, all instances should have 0 jobs
		flags = testutil.EmptyFlag()
		flags = testutil.WithGpssPort(flags, fmt.Sprintf("%d", _gpssPorts[0]))
		output, err = testutil.RunCliListInstance(suiteContext, flags)
		Expect(err).NotTo(HaveOccurred())
		log.Print(string(output))

		rows := strings.Split(string(output), "\n")
		Expect(len(rows)).To(Equal(5)) // 0: header, 1-3: instances, 4: empty row
		compareInstances(parseListInstanceRows(rows[1:4]))

		flags = testutil.EmptyFlag()
		flags = testutil.WithArgument(flags, caseName)
		flags = testutil.WithQeof(flags)
		flags = testutil.WithGpssPort(flags, fmt.Sprintf("%d", _gpssPorts[0]))
		output, err = testutil.RunCliStart(suiteContext, flags)
		log.Print(string(output))
		Expect(err).NotTo(HaveOccurred())

		// wait job scheduled
		time.Sleep(2 * time.Second)

		// list instances, there should be 4 lines, including 1 header and 3 instances, one of the worker should have 1 job
		flags = testutil.EmptyFlag()
		flags = testutil.WithGpssPort(flags, fmt.Sprintf("%d", _gpssPorts[0]))
		output, err = testutil.RunCliListInstance(suiteContext, flags)
		Expect(err).NotTo(HaveOccurred())
		log.Print(string(output))

		rows = strings.Split(string(output), "\n")
		Expect(len(rows)).To(Equal(5)) // 0: header, 1-3: instances, 4: empty row
		compareInstances(parseListInstanceRows(rows[1:4]))
	})
})
