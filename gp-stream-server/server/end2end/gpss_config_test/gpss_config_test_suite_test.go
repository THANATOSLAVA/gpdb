package gpss_config_test_test

import (
	"fmt"
	"os/exec"
	"testing"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/common"
	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
	. "github.com/pivotal/gp-stream-server/server/end2end"
	"github.com/pivotal/gp-stream-server/utils/testhelper"
	"google.golang.org/grpc"
)

func TestGpssConfigTest(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "GpssConfigTest Suite")
}

var gpssPath string = "../../../gpss"
var _ = BeforeSuite(func() {
	SetUp()
})

var _ = AfterSuite(func() {
	Clean()
})

var _ = Describe("Gpfdist config test", func() {
	BeforeEach(func() {
		if GpssProcess != nil {
			GpssProcess.Kill()
		}
	})

	AfterEach(func() {
		if GpssProcess != nil {
			GpssProcess.Kill()
		}
	})

	It("External table gpfdist address is invalid", func() {
		// Start gpss
		cmd := exec.Command(gpssPath, "invalid_host.json")
		if err := cmd.Start(); err != nil {
			Fail(fmt.Sprintf("Could not run gpss: %v", err))
		}
		WaitForGpssStarted()
		GpssProcess = cmd.Process

		// Start client
		config, err := common.GetConfig("invalid_host.json")
		if err != nil {
			Fail(err.Error())
		}
		conn, err := grpc.Dial(config.GrpcAddress(), grpc.WithInsecure())
		if err != nil {
			Fail(fmt.Sprintf("Could not connect to gpss: %v", err))
		}
		GpssClient = api.NewGpssClient(conn)
		//init table
		testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS tbl_int;")
		testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_int(c1 int);")
		testhelper.AssertQueryRuns(TestdbConn, "INSERT INTO tbl_int values(1)")

		request := &api.OpenRequest{
			SchemaName: "public",
			TableName:  "tbl_int",
			Option: &api.OpenRequest_InsertOption{
				InsertOption: &api.InsertOption{
					InsertColumns: []string{"c1"},
					TruncateTable: true,
				}},
		}
		session, err := ConnectGpss(request)
		Expect(err).Should(BeNil())

		value := int32(15432)
		WriteInt32(session, value)

		err = DisConnectGpss(session)
		Expect(err).ShouldNot(BeNil())
		result := make([]int, 0)
		TestdbConn.Select(&result, "select count(*)  from pg_exttable where urilocation[1] LIKE '%gpfdist://longhostname.example.com:5001%';")
		Expect(result[0]).To(Equal(1))
	})

	It("Gpfdist bind address is invalid", func() {
		// Start gpss
		cmd := exec.Command(gpssPath, "invalid_bind_address.json")
		err := cmd.Run()
		GpssProcess = cmd.Process
		Expect(err).ShouldNot(BeNil())
	})
})
