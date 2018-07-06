package end2end

import (
	"fmt"
	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/greenplum-db/gpss/kafkaload"
	"github.com/greenplum-db/gpss/utils/db"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/onsi/gomega/gexec"
	"os/exec"
	"testing"
)

func TestEndToEnd(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "EndToEnd Suite")
}

var testdbConn db.GPDBConnection
var _ = BeforeSuite(func() {
	var err error
	gplog.InitializeLogging("gpkafkaload_end2end", "./")
	exec.Command("dropdb", "-h", "localhost", "-U", "gpadmin", "testdb").Run()
	err = exec.Command("createdb", "-h", "localhost", "-U", "gpadmin", "testdb").Run()
	if err != nil {
		Fail(fmt.Sprintf("Could not create testdb: %v", err))
	}

	configFile := getConfigPath("simple_correct.yml")
	config := kafkaload.ParseConfig(configFile)
	testdbConn, err = db.OpenDBConn("testdb", config.User, config.Host, config.Port)
	if err != nil {
		Fail(fmt.Sprintf("Could not connect to database testdb: %v", err))
	}
})
var _ = AfterSuite(func() {
	if testdbConn != nil {
		testdbConn.Close()
	}
	gexec.CleanupBuildArtifacts()
})
