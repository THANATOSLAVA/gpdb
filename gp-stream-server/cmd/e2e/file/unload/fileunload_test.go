package fileload_test

import (
	"context"
	"fmt"
	"os"
	"time"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/cmd/e2e/testutil"
)

var _ = Describe("file unload end to end integration tests", func() {
	Describe("file unload failed", func() {
		It("no table and query", func() {
			var output testutil.CliOutput
			var err error
			ctx, canl := context.WithTimeout(totalCtx, time.Minute)
			defer canl()
			configFile := testutil.GetTestDataPath("end2end_file_unload_no_table_and_query.yml")
			flag := testutil.WithArgument(testutil.EmptyFlag(), configFile)
			flag = testutil.WithQeof(flag)
			// Due to the time issue, don't check the load result. Instead, check the wait output.
			_, _ = loader.Load(ctx, flag)
			output, err = loader.Wait(ctx) // to free resources
			Expect(err).NotTo(BeNil())
			// Error message will be different if kerberos enabled
			Expect(output).To(
				SatisfyAny(
					testutil.MatchPattern(`gpdb source tables and queries: no member exists`)))
		})

		It("table no name", func() {
			var output testutil.CliOutput
			var err error
			ctx, canl := context.WithTimeout(totalCtx, time.Minute)
			defer canl()
			configFile := testutil.GetTestDataPath("end2end_file_unload_table_no_name.yml")
			flag := testutil.WithArgument(testutil.EmptyFlag(), configFile)
			flag = testutil.WithQeof(flag)
			// Due to the time issue, don't check the load result. Instead, check the wait output.
			_, _ = loader.Load(ctx, flag)
			output, err = loader.Wait(ctx) // to free resources
			Expect(err).NotTo(BeNil())
			// Error message will be different if kerberos enabled
			Expect(output).To(
				SatisfyAny(
					testutil.MatchPattern(`missing table name in gpdb source table`)))
		})

		It("unsupported target format", func() {
			var output testutil.CliOutput
			var err error
			ctx, canl := context.WithTimeout(totalCtx, time.Minute)
			defer canl()
			configFile := testutil.GetTestDataPath("end2end_file_unload_unsupport_target_format.yml")
			flag := testutil.WithArgument(testutil.EmptyFlag(), configFile)
			flag = testutil.WithQeof(flag)
			// Due to the time issue, don't check the load result. Instead, check the wait output.
			_, _ = loader.Load(ctx, flag)
			output, err = loader.Wait(ctx) // to free resources
			Expect(err).NotTo(BeNil())
			// Error message will be different if kerberos enabled
			Expect(output).To(
				SatisfyAny(
					testutil.MatchPattern(`format is not supported for foreign target yet`)))
		})
	})
	Describe("file load end_to_end runs successfully", func() {
		var (
			ctx  context.Context
			canl context.CancelFunc
		)
		BeforeEach(func() {
			ctx, canl = context.WithTimeout(totalCtx, time.Minute)
		})

		It("query to csv", func() {
			var output testutil.CliOutput
			caseName := "end2end_file_unload_single_query_to_single_csv"
			defer canl()
			_ = prepareRows(5)
			configFile := testutil.GetTestDataPath(caseName + ".yml")
			flag := testutil.WithArgument(testutil.EmptyFlag(), configFile)
			flag = testutil.WithQeof(flag)
			_, err := loader.Load(ctx, flag)
			Expect(err).To(BeNil())
			output, err = loader.Wait(ctx)
			for _, l := range output {
				fmt.Println(l)
			}
			Expect(err).To(BeNil())

			same, err := testutil.SameFileIgnoreLineOrder(testutil.GetTestDataPath(caseName+".csv"), "/tmp/"+caseName+".csv", testutil.CsvLineEqual)
			Expect(err).NotTo(HaveOccurred())
			Expect(same).To(BeTrue())
			os.Remove("/tmp/" + caseName + ".csv")
		})

		It("query to csv with ALERT", func() {
			f, err := os.Create("/home/gpadmin/alert_test.sh")
			Expect(err).To(BeNil())
			str := `#! /bin/bash
echo $GPSSJOB_NAME becomes $GPSSJOB_STATUS because $GPSSJOB_DETAIL  >> /home/gpadmin/output.txt`
			_, err = f.WriteString(str)
			Expect(err).To(BeNil())
			err = f.Chmod(0777)
			Expect(err).To(BeNil())
			err = f.Close()
			Expect(err).To(BeNil())

			var output testutil.CliOutput
			caseName := "end2end_file_unload_single_query_to_single_csv_alert"
			defer canl()
			_ = prepareRows(5)
			configFile := testutil.GetTestDataPath(caseName + ".yml")
			flag := testutil.WithArgument(testutil.EmptyFlag(), configFile)
			flag = testutil.WithQeof(flag)
			_, err = loader.Load(ctx, flag)
			Expect(err).To(BeNil())
			output, err = loader.Wait(ctx)
			for _, l := range output {
				fmt.Println(l)
			}
			Expect(err).To(BeNil())

			same, err := testutil.SameFileIgnoreLineOrder(testutil.GetTestDataPath(caseName+".csv"), "/tmp/"+caseName+".csv", testutil.CsvLineEqual)
			Expect(err).NotTo(HaveOccurred())
			Expect(same).To(BeTrue())
			os.Remove("/tmp/" + caseName + ".csv")

			time.Sleep(5 * time.Second)
			content, err := os.ReadFile("/home/gpadmin/output.txt")
			if err != nil {
				fmt.Println(err)
			}
			strContent := string(content)
			Expect(string(strContent)).To(ContainSubstring(("end2end_file_unload_single_query_to_single_csv_alert becomes JobStatusSuccess because job finish successfully")))

			err = os.Remove("/home/gpadmin/alert_test.sh")
			Expect(err).To(BeNil())
			err = os.Remove("/home/gpadmin/output.txt")
			Expect(err).To(BeNil())

		})

		It("query to csv, custom delimiter", func() {
			var output testutil.CliOutput
			caseName := "end2end_file_unload_single_query_to_single_csv_custom_delimiter"
			defer canl()
			_ = prepareRows(5)
			configFile := testutil.GetTestDataPath(caseName + ".yml")
			flag := testutil.WithArgument(testutil.EmptyFlag(), configFile)
			flag = testutil.WithQeof(flag)
			_, err := loader.Load(ctx, flag)
			Expect(err).To(BeNil())
			output, err = loader.Wait(ctx)
			for _, l := range output {
				fmt.Println(l)
			}
			Expect(err).To(BeNil())

			same, err := testutil.SameFileIgnoreLineOrder(testutil.GetTestDataPath(caseName+".csv"), "/tmp/"+caseName+".csv", testutil.CsvLineEqual)
			Expect(err).NotTo(HaveOccurred())
			Expect(same).To(BeTrue())
			os.Remove("/tmp/" + caseName + ".csv")
		})

		It("query to csv, no header", func() {
			var output testutil.CliOutput
			caseName := "end2end_file_unload_single_query_to_single_csv_no_header"
			defer canl()
			_ = prepareRows(5)
			configFile := testutil.GetTestDataPath(caseName + ".yml")
			flag := testutil.WithArgument(testutil.EmptyFlag(), configFile)
			flag = testutil.WithQeof(flag)
			_, err := loader.Load(ctx, flag)
			Expect(err).To(BeNil())
			output, err = loader.Wait(ctx)
			for _, l := range output {
				fmt.Println(l)
			}
			Expect(err).To(BeNil())

			same, err := testutil.SameFileIgnoreLineOrder(testutil.GetTestDataPath(caseName+".csv"), "/tmp/"+caseName+".csv", testutil.CsvLineEqual)
			Expect(err).NotTo(HaveOccurred())
			Expect(same).To(BeTrue())
			os.Remove("/tmp/" + caseName + ".csv")
		})

		It("query to csv, with null", func() {
			var output testutil.CliOutput
			caseName := "end2end_file_unload_single_query_to_single_csv_with_null"
			defer canl()

			_ = prepareRows(5)
			configFile := testutil.GetTestDataPath(caseName + ".yml")
			flag := testutil.WithArgument(testutil.EmptyFlag(), configFile)
			flag = testutil.WithQeof(flag)
			_, err := loader.Load(ctx, flag)
			Expect(err).To(BeNil())
			output, err = loader.Wait(ctx)
			for _, l := range output {
				fmt.Println(l)
			}
			Expect(err).To(BeNil())

			same, err := testutil.SameFileIgnoreLineOrder(testutil.GetTestDataPath(caseName+".csv"), "/tmp/"+caseName+".csv", testutil.CsvLineEqual)
			Expect(err).NotTo(HaveOccurred())
			Expect(same).To(BeTrue())
			os.Remove("/tmp/" + caseName + ".csv")
		})

		It("query to json", func() {
			var output testutil.CliOutput
			caseName := "end2end_file_unload_single_query_to_single_json"
			defer canl()
			defer os.Remove("/tmp/" + caseName + ".json")
			_ = prepareRows(5)
			configFile := testutil.GetTestDataPath(caseName + ".yml")
			flag := testutil.WithArgument(testutil.EmptyFlag(), configFile)
			flag = testutil.WithQeof(flag)
			_, err := loader.Load(ctx, flag)
			Expect(err).To(BeNil())
			output, err = loader.Wait(ctx)
			for _, l := range output {
				fmt.Println(l)
			}
			Expect(err).To(BeNil())

			same, err := testutil.SameFileIgnoreLineOrder(testutil.GetTestDataPath(caseName+".json"), "/tmp/"+caseName+".json", testutil.JsonLineEqual)
			Expect(err).NotTo(HaveOccurred())
			Expect(same).To(BeTrue())
		})

		It("table to csv ", func() {
			var output testutil.CliOutput
			caseName := "end2end_file_unload_single_table_to_single_csv"
			defer canl()
			_ = prepareRows(5)
			configFile := testutil.GetTestDataPath(caseName + ".yml")
			flag := testutil.WithArgument(testutil.EmptyFlag(), configFile)
			flag = testutil.WithQeof(flag)
			_, err := loader.Load(ctx, flag)
			Expect(err).To(BeNil())
			output, err = loader.Wait(ctx)
			for _, l := range output {
				fmt.Println(l)
			}
			Expect(err).To(BeNil())

			same, err := testutil.SameFileIgnoreLineOrder(testutil.GetTestDataPath(caseName+".csv"), "/tmp/"+caseName+".csv", testutil.CsvLineEqual)
			Expect(err).NotTo(HaveOccurred())
			Expect(same).To(BeTrue())
			os.Remove("/tmp/" + caseName + ".csv")
		})

		It("table to csv with column alias", func() {
			var output testutil.CliOutput
			caseName := "end2end_file_unload_single_table_alias_to_single_csv"
			defer canl()
			_ = prepareRows(5)
			configFile := testutil.GetTestDataPath(caseName + ".yml")
			flag := testutil.WithArgument(testutil.EmptyFlag(), configFile)
			flag = testutil.WithQeof(flag)
			_, err := loader.Load(ctx, flag)
			Expect(err).To(BeNil())
			output, err = loader.Wait(ctx)
			for _, l := range output {
				fmt.Println(l)
			}
			Expect(err).To(BeNil())

			same, err := testutil.SameFileIgnoreLineOrder(testutil.GetTestDataPath(caseName+".csv"), "/tmp/"+caseName+".csv", testutil.CsvLineEqual)
			Expect(err).NotTo(HaveOccurred())
			Expect(same).To(BeTrue())
			os.Remove("/tmp/" + caseName + ".csv")
		})

		It("table to json", func() {
			var output testutil.CliOutput
			caseName := "end2end_file_unload_single_table_to_single_json"
			defer canl()
			defer os.Remove("/tmp/" + caseName + ".json")
			_ = prepareRows(5)
			configFile := testutil.GetTestDataPath(caseName + ".yml")
			flag := testutil.WithArgument(testutil.EmptyFlag(), configFile)
			flag = testutil.WithQeof(flag)
			_, err := loader.Load(ctx, flag)
			Expect(err).To(BeNil())
			output, err = loader.Wait(ctx)
			for _, l := range output {
				fmt.Println(l)
			}
			Expect(err).To(BeNil())

			same, err := testutil.SameFileIgnoreLineOrder(testutil.GetTestDataPath(caseName+".json"), "/tmp/"+caseName+".json", testutil.JsonLineEqual)
			Expect(err).NotTo(HaveOccurred())
			Expect(same).To(BeTrue())
		})

		It("table and queries to multi targets", func() {
			var output testutil.CliOutput
			caseName := "end2end_file_unload_tables_and_queries_to_multi_target"
			defer canl()
			_ = prepareRows(5)
			configFile := testutil.GetTestDataPath(caseName + ".yml")
			flag := testutil.WithArgument(testutil.EmptyFlag(), configFile)
			flag = testutil.WithQeof(flag)
			_, err := loader.Load(ctx, flag)
			Expect(err).To(BeNil())
			output, err = loader.Wait(ctx)
			for _, l := range output {
				fmt.Println(l)
			}
			Expect(err).To(BeNil())

			same, err := testutil.SameFileIgnoreLineOrder(testutil.GetTestDataPath(caseName+".csv"), "/tmp/"+caseName+".csv", testutil.CsvLineEqual)
			Expect(err).NotTo(HaveOccurred())
			Expect(same).To(BeTrue())

			same, err = testutil.SameFileIgnoreLineOrder(testutil.GetTestDataPath(caseName+".json"), "/tmp/"+caseName+".json", testutil.JsonLineEqual)
			Expect(err).NotTo(HaveOccurred())
			Expect(same).To(BeTrue())
			os.Remove("/tmp/" + caseName + ".csv")
			os.Remove("/tmp/" + caseName + ".json")
		})

		It("table with huge records", func() {
			var output testutil.CliOutput
			caseName := "end2end_file_unload_huge_table_records"
			defer canl()

			rows := 100000
			_ = prepareRandomRows(rows)
			configFile := testutil.GetTestDataPath(caseName + ".yml")
			flag := testutil.WithArgument(testutil.EmptyFlag(), configFile)
			flag = testutil.WithQeof(flag)
			_, err := loader.Load(ctx, flag)
			Expect(err).To(BeNil())
			output, err = loader.Wait(ctx)
			for _, l := range output {
				fmt.Println(l)
			}
			Expect(err).To(BeNil())

			generatedRows, err := countFileLines("/tmp/" + caseName + ".csv")
			Expect(err).NotTo(HaveOccurred())
			Expect(generatedRows).To(Equal(rows))
			os.Remove("/tmp/" + caseName + ".csv")
		})
	})
})
