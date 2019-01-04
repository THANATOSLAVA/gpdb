package end2end

import (
	"net/http"
	"time"

	"github.com/greenplum-db/gp-common-go-libs/testhelper"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	. "github.com/pivotal/gp-stream-server/kafkaload/end2end/test_utils"
)

var _ = PDescribe("debug server test", func() {
	It("Enable debug server", func() {
		testhelper.AssertQueryRuns(TestdbConn.Connection(), "DROP TABLE IF EXISTS tbl_1_column_text;")
		testhelper.AssertQueryRuns(TestdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 TEXT);")

		configFile := GetConfigPath("simple_correct.yml")

		_, jobID, _ := Loader.KafkaLoaderDebug(configFile, "9999")
		ok := false
		for i := 0; i < 5; i++ {
			resp, err := http.Get("http://127.0.0.1:9999/debug/pprof/")
			if err == nil && resp.StatusCode == 200 {
				ok = true
				break
			}
			time.Sleep(time.Second)
		}

		KafkaStop(jobID)
		Expect(ok).To(BeTrue())
	})
})
