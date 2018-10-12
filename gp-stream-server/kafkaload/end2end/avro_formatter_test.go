package end2end

import (
	"fmt"
	"io/ioutil"
	"os"
	"os/exec"
	"strconv"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/greenplum-db/gp-common-go-libs/testhelper"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	. "github.com/pivotal/gp-stream-server/kafkaload/common"
)

func generateAvroData(records int) []byte {
	_, err := exec.LookPath("avro_datagen")
	if err != nil {
		Fail(fmt.Sprintf("Cannot find 'avro_datagen': %v", err))
	}

	filepath := fmt.Sprintf("/tmp/avro_%d", os.Getpid())
	cmd := exec.Command("avro_datagen", filepath, strconv.Itoa(records))
	_, err = cmd.CombinedOutput()
	if err != nil {
		Fail(fmt.Sprintf("avro_datagen failed: %v", err))
	}

	data, err := ioutil.ReadFile(filepath)
	if err != nil {
		Fail(fmt.Sprintf("read file failed: %v", err))
	}

	os.Remove(filepath)
	return data
}

var _ = Describe("gpkafka avro formatter end to end integration tests", func() {

	Describe("gpkafka avro formatter runs successfully", func() {
		BeforeEach(func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP TABLE IF EXISTS tbl_avro;")
		})

		It("load one avro message with schema included in message", func() {

			testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_avro(c1 json);")

			records := 100
			data := generateAvroData(records)
			data = data[8:] // skip 8 bytes header as it will be added by gpkafka
			configFile := getConfigPath("end2end_test_avro_formatter.yml")
			config := ParseConfig(configFile)

			source := &config.Kafka.Input.Source
			truncateTopic(source.Brokers, source.Topic, []int32{0})
			writeToTopic([]string{string(data)}, source.Brokers,
				source.Topic, 0, 0)

			output, err := kafkaLoaderEndEOF(configFile)
			gplog.Debug("kafka load output: %v", output)
			gplog.Debug("kafka load error: %v", err)

			result := make([]int, 0)
			testdbConn.Select(&result, "SELECT COUNT(*) FROM tbl_avro")
			Expect(result[0]).To(Equal(records))
		})
	})
})
