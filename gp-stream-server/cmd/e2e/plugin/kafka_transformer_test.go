package plugin_test

import (
	"context"
	"fmt"
	"time"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/cmd/e2e/testutil"
	"github.com/pivotal/gp-stream-server/utils/testhelper"
)

var _ = Describe("KafkaTransformerTest", func() {
	var (
		ctx        context.Context
		cancelFunc context.CancelFunc
		table      = "tbl_plugin_test"
		brokers    = "127.0.0.1:9092"
	)
	BeforeEach(func() {
		ctx, cancelFunc = context.WithTimeout(context.Background(), 1*time.Minute)

		var output <-chan string
		var err error
		// because plugin can only be loaded once, so we need to restart gpss before every case...
		gpssCommand, output, err = testutil.StartDefaultGpssServerWithoutTest(suiteContext, testutil.EmptyFlag())
		go func() {
			for s := range output {
				fmt.Println(s)
			}
		}()
		Expect(err).NotTo(HaveOccurred())

		testhelper.AssertQueryRuns(testDB, "DROP TABLE IF EXISTS tbl_plugin_test;")
		testhelper.AssertQueryRuns(testDB, "CREATE TABLE tbl_plugin_test(A INT, B INT, C INT);")
	})

	AfterEach(func() {
		testutil.ShutdownGpssAndSaveCoverageProfile(gpssCommand)
		cancelFunc()
	})

	It("kafka simple transformer test v2", func() {
		count := 21
		testutil.CreateTopic("test", 1, brokers)
		messages := make([]string, count)
		for i := 0; i < count; i++ {
			messages[i] = fmt.Sprintf(`{"A": %d, "B": %d}`, i, 10+i)
		}
		testutil.WriteToTopic(messages, brokers, "test", 0, 0, true)

		jobConfigFile := testutil.GetTestDataPath("end2end_kafka_transformer.yml")
		_, output, err := testutil.GpsscliLoad(ctx, jobConfigFile)
		fmt.Println(string(output))
		Expect(err).NotTo(HaveOccurred())

		result := []struct {
			A int
			B int
			C int
		}{}
		_ = testDB.Select(&result, fmt.Sprintf("SELECT * FROM %s ORDER BY A", table))
		Expect(len(result)).To(Equal(count))

		for i := 0; i < count; i++ {
			r := result[i]
			Expect(r.A).To(Equal(i))
			Expect(r.B).To(Equal(i + 10))
			Expect(r.C).To(Equal(r.A + r.B))
		}
	})

	It("kafka simple transformer test v3", func() {
		count := 21
		testutil.CreateTopic("test", 1, brokers)
		messages := make([]string, count)
		for i := 0; i < count; i++ {
			messages[i] = fmt.Sprintf(`{"A": %d, "B": %d}`, i, 10+i)
		}
		testutil.WriteToTopic(messages, brokers, "test", 0, 0, true)

		jobConfigFile := testutil.GetTestDataPath("end2end_kafka_transformer_v3.yml")
		_, output, err := testutil.GpsscliLoad(ctx, jobConfigFile)
		fmt.Println(string(output))
		Expect(err).NotTo(HaveOccurred())

		result := []struct {
			A int
			B int
			C int
		}{}
		_ = testDB.Select(&result, fmt.Sprintf("SELECT * FROM %s ORDER BY A", table))
		Expect(len(result)).To(Equal(count))

		for i := 0; i < count; i++ {
			r := result[i]
			Expect(r.A).To(Equal(i))
			Expect(r.B).To(Equal(i + 10))
			Expect(r.C).To(Equal(r.A + r.B))
		}
	})

	It("kafka simple transformer reject test", func() {
		count := 21
		testutil.CreateTopic("test", 1, brokers)
		messages := make([]string, count)
		for i := 0; i < count; i++ {
			messages[i] = fmt.Sprintf(`{"A": %d, "B": %d}`, i, 10+i)
		}
		testutil.WriteToTopic(messages, brokers, "test", 0, 0, true)

		jobConfigFile := testutil.GetTestDataPath("end2end_kafka_transformer_reject.yml")
		_, output, err := testutil.GpsscliLoad(ctx, jobConfigFile)
		fmt.Println(string(output))
		Expect(err).NotTo(HaveOccurred())

		result := []struct {
			A int
			B int
			C int
		}{}
		_ = testDB.Select(&result, fmt.Sprintf("SELECT * FROM %s ORDER BY A", table))
		Expect(len(result)).To(Equal(0))
	})

	It("kafka simple transformer init error test", func() {
		jobConfigFile := testutil.GetTestDataPath("end2end_kafka_transformer_init_error.yml")
		_, output, err := testutil.GpsscliLoad(ctx, jobConfigFile)
		fmt.Println(string(output))
		Expect(err).To(HaveOccurred())
		Expect(string(output)).To(ContainSubstring("error init transformer"))
	})

	It("kafka simple transformer wrong so test", func() {
		jobConfigFile := testutil.GetTestDataPath("end2end_kafka_transformer_wrong_so.yml")
		_, output, err := testutil.GpsscliLoad(ctx, jobConfigFile)
		fmt.Println(string(output))
		Expect(err).To(HaveOccurred())
		Expect(string(output)).To(ContainSubstring("error load transformer"))
	})

	It("kafka simple transformer wrong init func test", func() {
		jobConfigFile := testutil.GetTestDataPath("end2end_kafka_transformer_wrong_init_func.yml")
		_, output, err := testutil.GpsscliLoad(ctx, jobConfigFile)
		fmt.Println(string(output))
		Expect(err).To(HaveOccurred())
		Expect(string(output)).To(ContainSubstring("error load transformer"))
	})

	It("kafka simple transformer wrong transform func test", func() {
		jobConfigFile := testutil.GetTestDataPath("end2end_kafka_transformer_wrong_transform_func.yml")
		_, output, err := testutil.GpsscliLoad(ctx, jobConfigFile)
		fmt.Println(string(output))
		Expect(err).To(HaveOccurred())
		Expect(string(output)).To(ContainSubstring("error load transformer"))
	})
})
