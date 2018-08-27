package end2end

import (
	"fmt"
	"os/exec"
	"testing"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/greenplum-db/gp-common-go-libs/testhelper"
	. "github.com/greenplum-db/gpss/kafkaload/common"
	"github.com/greenplum-db/gpss/utils/db"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/onsi/gomega/gexec"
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
	config := ParseConfig(configFile)
	testdbConn, err = db.OpenDBConn("testdb", config.User, config.Host, config.Port)
	if err != nil {
		Fail(fmt.Sprintf("Could not connect to database testdb: %v", err))
	}

	testhelper.AssertQueryRuns(testdbConn.Connection(), `
	CREATE OR REPLACE FUNCTION delimited_in() RETURNS record
	AS '$libdir/gpfmt_delimiter.so', 
	'formatter_import'	LANGUAGE C STABLE;`)

	testhelper.AssertQueryRuns(testdbConn.Connection(), `
	CREATE OR REPLACE FUNCTION avro_in() RETURNS record
	AS '$libdir/gpfmt_avro.so',
	'avro_import' LANGUAGE C STABLE;`)

	testhelper.AssertQueryRuns(testdbConn.Connection(), `
	CREATE OR REPLACE FUNCTION json_in() RETURNS record
	AS '$libdir/gpfmt_json.so',
	'json_import'	LANGUAGE C STABLE;`)

	testhelper.AssertQueryRuns(testdbConn.Connection(), `
	CREATE OR REPLACE FUNCTION confluent_avro_in() RETURNS record
	AS '$libdir/gpfmt_confluent_avro.so',
	'confluent_avro_import'	LANGUAGE C STABLE;`)
})
var _ = AfterSuite(func() {
	if testdbConn != nil {
		testdbConn.Close()
	}
	gexec.CleanupBuildArtifacts()
})
