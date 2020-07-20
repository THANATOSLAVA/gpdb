package pgbouncer_test

import (
	"context"
	"fmt"
	"io/ioutil"
	"os/exec"
	"os/user"
	"strconv"
	"syscall"
	"testing"
	"time"

	"github.com/confluentinc/confluent-kafka-go/kafka"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/cmd/e2e/testutil"
	"github.com/pivotal/gp-stream-server/utils/db"
)

var (
	totalCtx, endAll = context.WithTimeout(context.Background(), 30*time.Minute)
	gpsscmd          *exec.Cmd
	pgbcmd           *exec.Cmd
	output           <-chan string
	testdb           db.GPDBConnection
)

func TestPgbouncer(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Pgbouncer Suite")
}

const broker = "127.0.0.1:9092"
const topic = "test3"
const partitions = 3

var _ = BeforeSuite(func() {
	var err error
	u, err := user.Current()
	Expect(err).NotTo(HaveOccurred())
	pgbcmd = exec.CommandContext(totalCtx, "pgbouncer", "/tmp/pgbouncer.ini")
	if u.Username == "root" {
		u, _ := user.Lookup("gpadmin")
		uid, _ := strconv.Atoi(u.Uid)
		gid, _ := strconv.Atoi(u.Gid)
		pgbcmd.SysProcAttr = &syscall.SysProcAttr{}
		pgbcmd.SysProcAttr.Credential = &syscall.Credential{Uid: uint32(uid), Gid: uint32(gid)}
	}
	err = pgbcmd.Start()
	Expect(err).NotTo(HaveOccurred())

	testutil.CreateTopic(topic, partitions, broker)

	testdb = testutil.OpenTestDbConnection()

	gpsscmd, output, err = testutil.StartDefaultGpssServer(totalCtx, testutil.EmptyFlag())
	Expect(err).NotTo(HaveOccurred())
})

var _ = AfterSuite(func() {
	testutil.ShutdownGpssAndSaveCoverageProfile(gpsscmd)
	// Wait for gpss to close stdout pipe
	for range output {
	}
	endAll()
	_ = pgbcmd.Wait()
})

var _ = Describe("Test gpss behind pgbouncer", func() {
	It("load single topic to 20 different tables at the same time behind pgbouncer", func() {
		numJobs := 20
		numLines := 10000
		testutil.TruncateTopic(broker, topic, []int32{0, 1, 2})
		messages := make([]string, numLines)
		for i := 0; i < numLines; i++ {
			messages[i] = fmt.Sprintf(`abcdefghijklmnopqrstuvwxyz%d`, i)
		}

		for i := 0; i < partitions; i++ {
			testutil.WriteToTopic(messages, broker, topic,
				int32(i), kafka.OffsetBeginning, true)
		}

		configTemplate := `
DATABASE: testdb
USER: gpadmin
HOST: localhost
PORT: 15433
KAFKA:
  INPUT:
    SOURCE:
      BROKERS: %s
      TOPIC: %s
    FORMAT: csv
    ERROR_LIMIT: 25
  OUTPUT:
    TABLE: tbl%d
  COMMIT:
    MAX_ROW: 1000
    MINIMAL_INTERVAL: 200
`
		var err error

		for i := 0; i < numJobs; i++ {
			q := fmt.Sprintf("CREATE TABLE tbl%d(a text)", i)
			testutil.AssertQueryRuns(testdb, q)
			configFile := fmt.Sprintf(configTemplate, broker, topic, i)
			filename := fmt.Sprintf("/tmp/job%d.yml", i)
			err = ioutil.WriteFile(filename, []byte(configFile), 0644)
			Expect(err).To(BeNil())

			flags := testutil.WithArgument(testutil.EmptyFlag(), filename)
			jobname := fmt.Sprintf("job%d", i)
			flags = testutil.WithJobName(flags, jobname)
			flags = testutil.WithForce(flags)
			_, err = testutil.RunCliSubmit(totalCtx, flags)
			Expect(err).To(BeNil())
			flags = testutil.WithArgument(testutil.EmptyFlag(), jobname)
			flags = testutil.WithQeof(flags)
			out, err := testutil.RunCliStart(totalCtx, flags)
			Expect(err).To(BeNil(), string(out))
		}

		for i := 0; i < numJobs; i++ {
			jobname := fmt.Sprintf("job%d", i)
			flags := testutil.WithArgument(testutil.EmptyFlag(), jobname)
			_, err = testutil.RunCliWait(totalCtx, flags)
			Expect(err).To(BeNil())

			q := fmt.Sprintf("SELECT COUNT(*) FROM tbl%d", i)
			var count []int
			err = testdb.Select(&count, q)
			Expect(err).To(BeNil())
			Expect(len(count)).To(Equal(1))
			Expect(count[0]).To(Equal(numLines))
		}
	})

	It("merge from single topic to 20 different tables behind pgbouncer ", func() {
		numJobs := 20
		configTemplate := `
DATABASE: testdb
USER: gpadmin
HOST: localhost
PORT: 15433
VERSION: 2
KAFKA:
   INPUT:
      SOURCE:
        BROKERS: %s
        TOPIC: %s
      KEY:
        COLUMNS:
        - NAME: key
          TYPE: bytea
        FORMAT: BINARY
      VALUE:
        COLUMNS:
        - NAME: value
          TYPE: json
        FORMAT: JSON
      META:
        COLUMNS:
          - NAME: meta
            TYPE: json
        FORMAT: json
      ERROR_LIMIT: 25
   OUTPUT:
      TABLE: tbl_merge%d
      MODE: MERGE
      MATCH_COLUMNS:
      - pk
      UPDATE_COLUMNS:
      - data
      - key
      ORDER_COLUMNS:
      - p
      - o
      MAPPING:
        - NAME: key
          EXPRESSION: encode(key, 'escape')
        - NAME: pk
          EXPRESSION: (value->>'pk')::int
        - NAME: data
          EXPRESSION: (value->>'data')::text
        - NAME: p
          EXPRESSION: (meta->>'partition')::int
        - NAME: o
          EXPRESSION: (meta->>'offset')::bigint
   COMMIT:
      MAX_ROW: 1000
      MINIMAL_INTERVAL: 200
`

		numLines := 10000
		numPartitions := 3
		testutil.TruncateTopic(broker, topic, []int32{0, 1, 2})
		beginOffsets := make([]int64, numPartitions)

		for part := 0; part < numPartitions; part++ {
			beginOffsets[part] = testutil.GetPartitionOffset(broker, topic, int32(part))
			messages := make([]string, numLines)
			key := make([]string, numLines)
			// Generate 1000 lines of sample data
			for i := 0; i < numLines; i++ {
				key[i] = fmt.Sprintf("key%d", i)
				messages[i] = fmt.Sprintf(`{"pk": %d, "data": "value%d"}`, i+part*numLines, i)
			}
			testutil.WriteToTopicWithKey(messages, key, broker, topic,
				int32(part), kafka.OffsetBeginning, false)

			// Update the first 500 lines with value*2
			for i := 0; i < numLines/2; i++ {
				key[i] = fmt.Sprintf("key%d", i)
				messages[i] = fmt.Sprintf(`{"pk": %d, "data": "value%d"}`, i+part*numLines, i*2)
			}
			testutil.WriteToTopicWithKey(messages[:numLines/2], key[:numLines/2], broker, topic,
				int32(part), kafka.OffsetBeginning, false)
		}

		var err error

		for i := 0; i < numJobs; i++ {
			q := fmt.Sprintf("CREATE TABLE tbl_merge%d(pk int, data text, key text, p int, o bigint);", i)
			testutil.AssertQueryRuns(testdb, q)
			configFile := fmt.Sprintf(configTemplate, broker, topic, i)
			filename := fmt.Sprintf("/tmp/job%d.yml", i)
			err = ioutil.WriteFile(filename, []byte(configFile), 0644)
			Expect(err).To(BeNil())

			flags := testutil.WithArgument(testutil.EmptyFlag(), filename)
			jobname := fmt.Sprintf("job_merge%d", i)
			flags = testutil.WithJobName(flags, jobname)
			flags = testutil.WithForce(flags)
			_, err = testutil.RunCliSubmit(totalCtx, flags)
			Expect(err).To(BeNil())
			flags = testutil.WithArgument(testutil.EmptyFlag(), jobname)
			flags = testutil.WithQeof(flags)
			out, err := testutil.RunCliStart(totalCtx, flags)
			Expect(err).To(BeNil(), string(out))
		}

		for i := 0; i < numJobs; i++ {
			jobname := fmt.Sprintf("job_merge%d", i)
			flags := testutil.WithArgument(testutil.EmptyFlag(), jobname)
			_, err = testutil.RunCliWait(totalCtx, flags)
			Expect(err).To(BeNil())

			result := []struct {
				PK   int
				Data string
				Key  string
				P    int
				O    int64
			}{}
			q := fmt.Sprintf("SELECT * from tbl_merge%d;", i)
			err = testdb.Select(&result, q)
			Expect(err).To(BeNil())
			Expect(len(result)).To(Equal(numLines * numPartitions))
			for _, r := range result {
				offset := r.O - beginOffsets[r.P]
				if r.PK%numLines < numLines/2 {
					// Value of first half is doubled, offset is 1000+
					// This part is produced after the first 1000 mesages.
					offset -= int64(numLines)
					Expect(r.Data).To(Equal(fmt.Sprintf("value%v", offset*2)))
					Expect(r.Key).To(Equal(fmt.Sprintf("key%v", offset)))
				} else {
					Expect(r.Key).To(Equal(fmt.Sprintf("key%v", offset)))
					Expect(r.Data).To(Equal(fmt.Sprintf("value%v", offset)))
				}
			}
		}
	})
})
