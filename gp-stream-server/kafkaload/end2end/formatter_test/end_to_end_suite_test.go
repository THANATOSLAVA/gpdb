package end2end

import (
	"fmt"
	"testing"
	"time"

	gpss "github.com/pivotal/gp-stream-server"

	"github.com/pivotal/gp-stream-server/services"
	"github.com/pivotal/gp-stream-server/utils/testhelper"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/common/jobconfig/kafkaconfig"
	. "github.com/pivotal/gp-stream-server/kafkaload/end2end/test_utils"
	"github.com/pivotal/gp-stream-server/utils/db"
)

func TestEndToEnd(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Formater Suite")
}

var _ = BeforeSuite(func() {
	ProjectPath = "../../.."
	SetUpWithGpss("kafka_cov_e2e_formatter")
	l, _ := services.NewLogger(&services.LoggerOption{ProgramName: gpss.ProgramNameGpssTest, Dir: "./"})
	gpss.InitGlobalLogger(l)
})

var _ = AfterSuite(func() {
	Clean()
})
var _ = BeforeEach(func() {
	fmt.Println(time.Now(), "Test started:", CurrentGinkgoTestDescription().TestText)
})

var _ = AfterEach(func() {
	fmt.Println(time.Now(), "Test finished:", CurrentGinkgoTestDescription().TestText)
})

func DropTable(dbConn db.GPDBConnection, tableName string) {
	testhelper.AssertQueryRuns(dbConn, GenDropTableSQL(tableName))
}

func TableAndHistoryTableTeardown(config *kafkaconfig.ForeignSourceJobConfig) {
	table := config.GetKafkaOutputTable()
	DropTable(TestdbConn, table)
	DropHistoryTables(TestdbConn)
	DropExternalTables(TestdbConn)
}
