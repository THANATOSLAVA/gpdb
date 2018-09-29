package end2end

import (
	"net/http"
	"time"

	"github.com/greenplum-db/gp-common-go-libs/testhelper"
	. "github.com/pivotal/gp-stream-server/kafkaload/common"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
)

var _ = Describe("debug server test", func() {
	It("Enable debug server", func() {
		testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP TABLE IF EXISTS tbl_1_column_text;")
		testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 TEXT);")

		configFile := getConfigPath("simple_correct.yml")
		config := ParseConfig(configFile)
		// create topic without writing message
		createTopic(config.Kafka.Input.Source.Topic, 1)

		proc, _, _ := kafkaLoaderDebug(configFile, "9999")
		ok := false
		for i := 0; i < 5; i++ {
			resp, err := http.Get("http://127.0.0.1:9999/debug/pprof/")
			if err == nil && resp.StatusCode == 200 {
				ok = true
				break
			}
			time.Sleep(time.Second)
		}

		proc.Kill()
		proc.Wait()
		Expect(ok).To(BeTrue())
	})
})
