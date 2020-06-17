package end2end

import (
	"fmt"
	"io/ioutil"
	"os"
	"os/exec"
	"strconv"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	. "github.com/pivotal/gp-stream-server/kafkaload/end2end/test_utils"
	"github.com/pivotal/gp-stream-server/utils/testhelper"
)

func generateAvroData(records int) []byte {
	_, err := exec.LookPath("avro_datagen")
	if err != nil {
		Fail(fmt.Sprintf("Cannot find 'avro_datagen': %v", err))
	}

	filepath := fmt.Sprintf("/tmp/avro_%d", os.Getpid())
	cmd := exec.Command("avro_datagen", filepath, strconv.Itoa(records))
	o, err := cmd.CombinedOutput()
	if err != nil {
		Fail(fmt.Sprintf("avro_datagen failed: %v %s", err, string(o)))
	}

	data, err := ioutil.ReadFile(filepath)
	if err != nil {
		Fail(fmt.Sprintf("read file failed: %v", err))
	}

	err = os.Remove(filepath)
	if err != nil {
		Fail(fmt.Sprintf("remove %s failed: %v", filepath, err))
	}

	return data
}

var _ = Describe("gpkafka avro formatter end to end integration tests", func() {

	Describe("gpkafka avro formatter runs successfully", func() {
		BeforeEach(func() {
			testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS tbl_avro;")
		})

		It("load one avro message with schema included in message", func() {

			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_avro(c1 json);")

			records := 100
			data := generateAvroData(records)
			data = data[8:] // skip 8 bytes header as it will be added by gpkafka
			configFile := GetConfigPath("end2end_test_avro_formatter.yml")
			config := ParseConfigForTest(configFile)

			source := &config.Source
			TruncateTopic(source.Brokers, source.Topic, []int32{0})
			WriteToTopic([]string{string(data)}, source.Brokers,
				source.Topic, 0, 0)

			output, _ := Loader.KafkaLoaderEndEOF(configFile)
			gplog.Debug("kafka load output: %v", output)

			result := make([]struct {
				C1 string
			}, 0)
			err := TestdbConn.Select(&result, "SELECT * FROM tbl_avro")
			Expect(err).To(BeNil())
			Expect(result).To(HaveLen(records))
			Expect(result[0].C1).To(ContainSubstring(`"photo": "A"`))
		})

		It("load one avro message with schema included in message, bytes field converted to base64", func() {

			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_avro(c1 json);")

			records := 100
			data := generateAvroData(records)
			data = data[8:] // skip 8 bytes header as it will be added by gpkafka
			configFile := GetConfigPath("end2end_test_avro_formatter_bytes_to_base64.yml")
			config := ParseConfigForTest(configFile)

			source := &config.Source
			TruncateTopic(source.Brokers, source.Topic, []int32{0})
			WriteToTopic([]string{string(data)}, source.Brokers,
				source.Topic, 0, 0)

			output, _ := Loader.KafkaLoaderEndEOF(configFile)
			gplog.Debug("kafka load output: %v", output)

			result := make([]struct {
				C1 string
			}, 0)
			err := TestdbConn.Select(&result, "SELECT * FROM tbl_avro")
			Expect(err).To(BeNil())
			Expect(result).To(HaveLen(records))
			Expect(result[0].C1).To(ContainSubstring(`"photo": "QQBCAA=="`))
		})
	})
})
