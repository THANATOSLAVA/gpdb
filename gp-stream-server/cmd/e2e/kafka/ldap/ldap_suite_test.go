package ldap_test

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"testing"
	"time"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/cmd/e2e/testutil"
	tutil "github.com/pivotal/gp-stream-server/kafkaload/end2end/test_utils"
	"github.com/pivotal/gp-stream-server/parse"
	"github.com/pivotal/gp-stream-server/utils/db"
)

var (
	totalCtx, endAll = context.WithTimeout(context.Background(), 30*time.Minute)
	loader           testutil.JobLoader
	gpsscmd          *exec.Cmd
	testdb           db.GPDBConnection
	brokers          = "127.0.0.1:9192"
	supportLDAP      = false
)

func TestLDAP(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "LDAP Suite")
}

var _ = BeforeSuite(func() {
	supportLDAP = testutil.SupportLDAP()
	if supportLDAP {
		testutil.CreateTopic("test-ldap", 1, brokers)
		testdb = testutil.OpenTestDbConnection()
		var err error
		gpsscmd, err = testutil.StartDefaultGpssServerNoOutput(totalCtx, testutil.EmptyFlag())
		Expect(err).NotTo(HaveOccurred())
	}
})

var _ = AfterSuite(func() {
	if gpsscmd != nil {
		testutil.ShutdownGpssAndSaveCoverageProfile(gpsscmd)
		testdb.Close()
	}
	endAll()
})

var _ = BeforeEach(func() {
	if !supportLDAP {
		Skip("current os doesn't support ldap service,skip the tests...")
		return
	}
	var err error
	loader, err = testutil.GetLoader()
	Expect(err).NotTo(HaveOccurred())
	fmt.Println(time.Now(), "Test started:", CurrentGinkgoTestDescription().TestText)
})

var _ = AfterEach(func() {
	fmt.Println(time.Now(), "Test finished:", CurrentGinkgoTestDescription().TestText)
})

var _ = Describe("kafka load with ldap end to end integration tests", func() {
	Describe("test integrated openldap authentication", func() {
		BeforeEach(func() {
			testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_kafka_sasl;")
			testutil.AssertQueryRuns(testdb, "CREATE TABLE tbl_kafka_sasl(c TEXT);")
			tutil.DropHistoryTables(testdb)
		})

		It("simple auth write and read", func() {
			numLines := 1000
			messages := make([]string, numLines)
			for i := 0; i < numLines; i++ {
				messages[i] = fmt.Sprintf("test message %d", i)
			}
			testutil.TruncateTopic("localhost:9192", "test-ldap", []int32{0})
			testutil.WriteToTopicWithSaslOptions(messages, "localhost:9194", "test-ldap", 0)

			configFile := testutil.GetTestDataPath("end2end_test_kafka_with_openldap_auth.yml")
			configData, err := os.ReadFile(configFile)
			Expect(err).To(BeNil())

			jc, err := parse.OmniParseToJobConfig(configData)
			Expect(err).To(BeNil())
			Expect(jc.ForeignSourceKafka).NotTo(BeNil())
			_, _, err = testutil.GpsscliLoad(context.Background(), configFile)
			Expect(err).To(Succeed())
			result := make([]int, 0)
			err = testdb.Select(&result, "SELECT count(*) from tbl_kafka_sasl;")
			Expect(err).To(BeNil())
			Expect(result[0]).To(Equal(numLines))
		})

		It("simple auth write and read with shadow password", func() {
			numLines := 1000
			messages := make([]string, numLines)
			for i := 0; i < numLines; i++ {
				messages[i] = fmt.Sprintf("test message %d", i)
			}
			testutil.TruncateTopic("localhost:9192", "test-ldap", []int32{0})
			testutil.WriteToTopicWithSaslOptions(messages, "localhost:9194", "test-ldap", 0)

			configFile := testutil.GetTestDataPath("end2end_test_kafka_with_openldap_auth_shadow_password.yml")
			configData, err := os.ReadFile(configFile)
			Expect(err).To(BeNil())

			jc, err := parse.OmniParseToJobConfig(configData)
			Expect(err).To(BeNil())
			Expect(jc.ForeignSourceKafka).NotTo(BeNil())
			_, _, err = testutil.GpsscliLoad(context.Background(), configFile)
			Expect(err).To(Succeed())
			result := make([]int, 0)
			err = testdb.Select(&result, "SELECT count(*) from tbl_kafka_sasl;")
			Expect(err).To(BeNil())
			Expect(result[0]).To(Equal(numLines))
		})

		It("ldap user not exist", func() {
			numLines := 1000
			messages := make([]string, numLines)
			for i := 0; i < numLines; i++ {
				messages[i] = fmt.Sprintf("test message %d", i)
			}
			testutil.TruncateTopic("localhost:9192", "test-ldap", []int32{0})
			testutil.WriteToTopicWithSaslOptions(messages, "localhost:9194", "test-ldap", 0)

			configFile := testutil.GetTestDataPath("end2end_test_kafka_with_openldap_auth_user_not_exist.yml")
			configData, err := os.ReadFile(configFile)
			Expect(err).To(BeNil())

			jc, err := parse.OmniParseToJobConfig(configData)
			Expect(err).To(BeNil())
			Expect(jc.ForeignSourceKafka).NotTo(BeNil())
			_, output, err := testutil.GpsscliLoad(context.Background(), configFile)
			Expect(err).NotTo(BeNil(), string(output))
		})

		It("ldap bad password", func() {
			numLines := 1000
			messages := make([]string, numLines)
			for i := 0; i < numLines; i++ {
				messages[i] = fmt.Sprintf("test message %d", i)
			}
			testutil.TruncateTopic("localhost:9192", "test-ldap", []int32{0})
			testutil.WriteToTopicWithSaslOptions(messages, "localhost:9194", "test-ldap", 0)

			configFile := testutil.GetTestDataPath("end2end_test_kafka_with_openldap_auth_bad_password.yml")
			configData, err := os.ReadFile(configFile)
			Expect(err).To(BeNil())

			jc, err := parse.OmniParseToJobConfig(configData)
			Expect(err).To(BeNil())
			Expect(jc.ForeignSourceKafka).NotTo(BeNil())
			_, output, err := testutil.GpsscliLoad(context.Background(), configFile)
			Expect(err).NotTo(BeNil(), string(output))
		})

		It("ldap protocol not match", func() {
			numLines := 1000
			messages := make([]string, numLines)
			for i := 0; i < numLines; i++ {
				messages[i] = fmt.Sprintf("test message %d", i)
			}
			testutil.TruncateTopic("localhost:9192", "test-ldap", []int32{0})
			testutil.WriteToTopicWithSaslOptions(messages, "localhost:9194", "test-ldap", 0)

			configFile := testutil.GetTestDataPath("end2end_test_kafka_with_openldap_auth_protocol_not_match.yml")
			configData, err := os.ReadFile(configFile)
			Expect(err).To(BeNil())

			jc, err := parse.OmniParseToJobConfig(configData)
			Expect(err).To(BeNil())
			Expect(jc.ForeignSourceKafka).NotTo(BeNil())
			_, output, err := testutil.GpsscliLoad(context.Background(), configFile)
			Expect(err).NotTo(BeNil(), string(output))
		})
	})
})
