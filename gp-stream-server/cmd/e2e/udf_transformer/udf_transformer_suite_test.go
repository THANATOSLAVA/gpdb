package udf_transformer_test

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/onsi/ginkgo/extensions/table"
	"github.com/pivotal/gp-stream-server/utils/testhelper"
	amqp "github.com/rabbitmq/amqp091-go"
	samqp "github.com/rabbitmq/rabbitmq-stream-go-client/pkg/amqp"
	"github.com/rabbitmq/rabbitmq-stream-go-client/pkg/message"
	"github.com/rabbitmq/rabbitmq-stream-go-client/pkg/stream"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/cmd/e2e/testutil"
	"github.com/pivotal/gp-stream-server/utils/db"
)

var (
	suiteContext, suiteCancelFunc = context.WithTimeout(context.Background(), 30*time.Minute)
	gpssCommand                   *exec.Cmd
	testDB                        db.GPDBConnection
	amqpConnection                *amqp.Connection
	streamEnvironment             *stream.Environment
)

const gpformatterUDF = `CREATE OR REPLACE FUNCTION formatter_in() RETURNS record
AS '$libdir/gpformatter.so', 'formatter_import'
LANGUAGE C STABLE;`

func TestUDFTransformer(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "UDF Transformer Suite")
}

var _ = BeforeSuite(func() {
	fmt.Println("suite init start...")
	var err error
	testDB = testutil.OpenTestDbConnection()
	testutil.AssertQueryRuns(testDB, gpformatterUDF)
	if testutil.SupportRabbitMQ() {
		fmt.Println("init rabbitmq for test suite...")
		conn, err := amqp.Dial("amqp://gpadmin:changeme@localhost:5672/vhost_gpss")
		Expect(err).ShouldNot(HaveOccurred())
		amqpConnection = conn

		fmt.Println("amqp connect success")

		env, err := stream.NewEnvironment(
			stream.NewEnvironmentOptions().SetUris([]string{"rabbitmq-stream://gpadmin:changeme@localhost:5552/vhost_gpss"}))
		Expect(err).ShouldNot(HaveOccurred())
		streamEnvironment = env
	} else {
		fmt.Println("rabbitmq not supported...")
	}
	gpssCommand, err = testutil.StartDefaultGpssServerNoOutput(suiteContext, testutil.EmptyFlag())
	Expect(err).NotTo(HaveOccurred())
	fmt.Println("suite init finished...")
})

var _ = AfterSuite(func() {
	fmt.Println("suite destroy start...")
	testDB.Close()
	suiteCancelFunc()
	if amqpConnection != nil {
		_ = amqpConnection.Close()
	}
	if streamEnvironment != nil {
		_ = streamEnvironment.Close()
	}
	testutil.ShutdownGpssAndSaveCoverageProfile(gpssCommand)
	fmt.Println("suite destroy finished...")
})

var _ = BeforeEach(func() {
	fmt.Println(time.Now(), "Test started:", CurrentGinkgoTestDescription().TestText)
})

var _ = AfterEach(func() {
	fmt.Println(time.Now(), "Test finished:", CurrentGinkgoTestDescription().TestText)
})

var _ = Describe("Udf Transformer Test", func() {
	Describe("file job udf transformer", func() {
		dataFile := "/tmp/udf_transformer_file"
		testTable := "tbl_transformer_test"
		BeforeEach(func() {
			testhelper.AssertQueryRuns(testDB, "DROP TABLE if exists tbl_transformer_test;")
			testhelper.AssertQueryRuns(testDB, "CREATE TABLE tbl_transformer_test(a int,b int,ab int,c text);")
			if testutil.SupportFunctionArgName(testDB) {
				simpleAdd := `
				CREATE OR REPLACE FUNCTION simple_add(o anyelement,properties json) RETURNS table(a int,b int,ab int,c text) AS $$
					SELECT o.c0,o.c1,o.c0+o.c1+(properties->>'base')::int,(properties->>'prefix')::text||o.c2
				$$ LANGUAGE sql;`
				testhelper.AssertQueryRuns(testDB, simpleAdd)
			} else {
				// gpdb5 doesn't support arg name
				simpleAdd := `
				CREATE OR REPLACE FUNCTION simple_add(o anyelement,properties json) RETURNS table(a int,b int,ab int,c text) AS $$
					SELECT $1.c0,$1.c1,$1.c0+$1.c1+($2->>'base')::int,($2->>'prefix')::text||$1.c2
				$$ LANGUAGE sql;`
				testhelper.AssertQueryRuns(testDB, simpleAdd)
			}
		})
		AfterEach(func() {
			os.Remove(dataFile)
			testhelper.AssertQueryRuns(testDB, "drop function if exists simple_add(anyelement,json);")
			testhelper.AssertQueryRuns(testDB, "DROP TABLE if exists tbl_transformer_test;")
		})
		table.DescribeTable("simple insert", func(configFileName string) {
			count := 34
			messages := make([]string, count)
			for i := 0; i < count; i++ {
				messages[i] = fmt.Sprintf("%d|%d|s%d", i, i+1, i)
			}
			testutil.WriteDataToFile(dataFile, messages)

			configFile := testutil.GetTestDataPath(configFileName)
			_, output, err := testutil.GpsscliLoad(suiteContext, configFile)
			fmt.Println(string(output))
			Expect(err).NotTo(HaveOccurred())

			var result []struct {
				A  int
				B  int
				AB int
				C  string
			}
			err = testDB.Select(&result, fmt.Sprintf("SELECT * FROM %s ORDER BY A", testTable))
			Expect(err).NotTo(HaveOccurred())
			Expect(len(result)).To(Equal(count))

			base := 10
			prefix := "p_"
			for i := 0; i < count; i++ {
				r := result[i]
				Expect(r.A).To(Equal(i))
				Expect(r.B).To(Equal(i + 1))
				Expect(r.AB).To(Equal(r.A + r.B + base))
				Expect(r.C).To(Equal(fmt.Sprintf("%ss%d", prefix, r.A)))
			}
		},
			table.Entry("insert", "end2end_udf_transformer_file_csv.yml"),
			table.Entry("insert v3", "end2end_udf_transformer_file_csv_v3.yml"),
			table.Entry("insert no columns", "end2end_udf_transformer_file_csv_no_columns.yml"),
			table.Entry("insert no columns v3", "end2end_udf_transformer_file_csv_no_columns_v3.yml"),
		)

		table.DescribeTable("simple correct csv insert, partial columns", func(file string) {
			// add a column with default value
			testhelper.AssertQueryRuns(testDB, "alter table tbl_transformer_test add column d text default 'ddd';")
			count := 34
			messages := make([]string, count)
			for i := 0; i < count; i++ {
				messages[i] = fmt.Sprintf("%d|%d|s%d", i, i+1, i)
			}
			testutil.WriteDataToFile(dataFile, messages)

			configFile := testutil.GetTestDataPath(file)
			_, output, err := testutil.GpsscliLoad(suiteContext, configFile)
			fmt.Println(string(output))
			Expect(err).NotTo(HaveOccurred())

			var result []struct {
				A  int
				B  int
				AB int
				C  string
				D  string
			}
			err = testDB.Select(&result, fmt.Sprintf("SELECT * FROM %s ORDER BY A", testTable))
			Expect(err).NotTo(HaveOccurred())
			Expect(len(result)).To(Equal(count))

			base := 10
			prefix := "p_"
			for i := 0; i < count; i++ {
				r := result[i]
				Expect(r.A).To(Equal(i))
				Expect(r.B).To(Equal(i + 1))
				Expect(r.AB).To(Equal(r.A + r.B + base))
				Expect(r.C).To(Equal(fmt.Sprintf("%ss%d", prefix, r.A)))
				// D should be default value
				Expect(r.D).To(Equal("ddd"))
			}
		},
			table.Entry("partial columns", "end2end_udf_transformer_file_csv.yml"),
			table.Entry("partial columns v3", "end2end_udf_transformer_file_csv_v3.yml"),
		)
		Describe("wrong function declaration", func() {
			table.DescribeTable("wrong function declaration", func(name, args, file string) {
				testhelper.AssertQueryRuns(testDB, "drop function if exists simple_add(anyelement,json);")
				simpleAdd := `
				CREATE OR REPLACE FUNCTION %s(%s) RETURNS table(a int,b int,ab int,c text) AS $$
					SELECT 1::int,1::int,1::int,'a'::text
				$$ LANGUAGE sql;`
				testhelper.AssertQueryRuns(testDB, fmt.Sprintf(simpleAdd, name, args))
				defer testhelper.AssertQueryRuns(testDB, fmt.Sprintf("drop function if exists %s(%s);", name, args))
				count := 1
				messages := make([]string, count)
				for i := 0; i < count; i++ {
					messages[i] = fmt.Sprintf("%d|%d|s%d", i, i+1, i)
				}
				testutil.WriteDataToFile(dataFile, messages)

				configFile := testutil.GetTestDataPath(file)
				_, output, err := testutil.GpsscliLoad(suiteContext, configFile)
				fmt.Println(string(output))
				Expect(err).To(HaveOccurred())
				Expect(output).To(ContainSubstring("function not exists"))
			},
				table.Entry("wrong name", "simple_add1", "o anyelement,properties json", "end2end_udf_transformer_file_csv.yml"),
				table.Entry("wrong name v3", "simple_add1", "o anyelement,properties json", "end2end_udf_transformer_file_csv_v3.yml"),
				table.Entry("less arg count", "simple_add", "properties json", "end2end_udf_transformer_file_csv.yml"),
				table.Entry("less arg count v3", "simple_add", "properties json", "end2end_udf_transformer_file_csv_v3.yml"),
				table.Entry("more arg count", "simple_add", "o anyelement,properties json,t int", "end2end_udf_transformer_file_csv.yml"),
				table.Entry("more arg count v3", "simple_add", "o anyelement,properties json,t int", "end2end_udf_transformer_file_csv_v3.yml"),
				table.Entry("wrong arg type", "simple_add", "o json,properties json", "end2end_udf_transformer_file_csv.yml"),
				table.Entry("wrong arg type v3", "simple_add", "o json,properties json", "end2end_udf_transformer_file_csv_v3.yml"),
			)
		})
		table.DescribeTable("mapping and transformer conflict", func(file string) {
			count := 1
			messages := make([]string, count)
			for i := 0; i < count; i++ {
				messages[i] = fmt.Sprintf("%d|%d|s%d", i, i+1, i)
			}
			testutil.WriteDataToFile(dataFile, messages)

			configFile := testutil.GetTestDataPath(file)
			_, output, err := testutil.GpsscliLoad(suiteContext, configFile)
			fmt.Println(string(output))
			Expect(err).To(HaveOccurred())
			Expect(output).To(ContainSubstring("config mapping and transformer conflict"))
		},
			table.Entry("v2", "end2end_udf_transformer_file_csv_conflicts.yml"),
			table.Entry("v2", "end2end_udf_transformer_file_csv_conflicts_v3.yml"),
		)
	})

	Describe("kafka job udf transformer", func() {
		kafkaBrokers := "127.0.0.1:9092"
		testTable := "tbl_transformer_test"
		testTopic := "testTopic"
		BeforeEach(func() {
			testhelper.AssertQueryRuns(testDB, "DROP TABLE if exists tbl_transformer_test;")
			testhelper.AssertQueryRuns(testDB, "CREATE TABLE tbl_transformer_test(a int,b int,ab int,c text);")
			if testutil.SupportFunctionArgName(testDB) {
				simpleAdd := `
				CREATE OR REPLACE FUNCTION simple_add(o anyelement,properties json) RETURNS table(a int,b int,ab int,c text) AS $$
					SELECT o.c0,o.c1,o.c0+o.c1+(properties->>'base')::int,(properties->>'prefix')::text||o.c2
				$$ LANGUAGE sql;`
				testhelper.AssertQueryRuns(testDB, simpleAdd)
			} else {
				// gpdb5 doesn't support arg name
				simpleAdd := `
				CREATE OR REPLACE FUNCTION simple_add(o anyelement,properties json) RETURNS table(a int,b int,ab int,c text) AS $$
					SELECT $1.c0,$1.c1,$1.c0+$1.c1+($2->>'base')::int,($2->>'prefix')::text||$1.c2
				$$ LANGUAGE sql;`
				testhelper.AssertQueryRuns(testDB, simpleAdd)
			}
			testutil.CreateTopic(testTopic, 1, kafkaBrokers)
		})
		AfterEach(func() {
			testhelper.AssertQueryRuns(testDB, "drop function if exists simple_add(anyelement,json);")
			testhelper.AssertQueryRuns(testDB, "DROP TABLE if exists tbl_transformer_test;")
		})
		table.DescribeTable("simple insert", func(file string) {
			count := 91
			messages := make([]string, count)
			for i := 0; i < count; i++ {
				messages[i] = fmt.Sprintf("%d|%d|s%d", i, i+1, i)
			}
			testutil.WriteToTopic(messages, kafkaBrokers, testTopic, 0, 0, true)

			configFile := testutil.GetTestDataPath(file)
			_, output, err := testutil.GpsscliLoad(suiteContext, configFile)
			fmt.Println(string(output))
			Expect(err).NotTo(HaveOccurred())

			var result []struct {
				A  int
				B  int
				AB int
				C  string
			}
			err = testDB.Select(&result, fmt.Sprintf("SELECT * FROM %s ORDER BY A", testTable))
			Expect(err).NotTo(HaveOccurred())
			Expect(len(result)).To(Equal(count))

			base := 10
			prefix := "p_"
			for i := 0; i < count; i++ {
				r := result[i]
				Expect(r.A).To(Equal(i))
				Expect(r.B).To(Equal(i + 1))
				Expect(r.AB).To(Equal(r.A + r.B + base))
				Expect(r.C).To(Equal(fmt.Sprintf("%ss%d", prefix, r.A)))
			}
		},
			table.Entry("v2", "end2end_udf_transformer_kafka_simple.yml"),
			table.Entry("v3", "end2end_udf_transformer_kafka_simple_v3.yml"),
		)

		table.DescribeTable("simple insert with filter", func(file string) {
			count := 91
			messages := make([]string, count)
			for i := 0; i < count; i++ {
				messages[i] = fmt.Sprintf("%d|%d|s%d", i, i+1, i)
			}
			testutil.WriteToTopic(messages, kafkaBrokers, testTopic, 0, 0, true)

			configFile := testutil.GetTestDataPath(file)
			_, output, err := testutil.GpsscliLoad(suiteContext, configFile)
			fmt.Println(string(output))
			Expect(err).NotTo(HaveOccurred())

			var result []struct {
				A  int
				B  int
				AB int
				C  string
			}
			err = testDB.Select(&result, fmt.Sprintf("SELECT * FROM %s ORDER BY A", testTable))
			Expect(err).NotTo(HaveOccurred())
			Expect(len(result)).To(Equal(10))

			base := 10
			prefix := "p_"
			k := 0
			for i := 0; i < count; i++ {
				if i%10 != 0 {
					continue
				}
				r := result[k]
				Expect(r.A).To(Equal(i))
				Expect(r.B).To(Equal(i + 1))
				Expect(r.AB).To(Equal(r.A + r.B + base))
				Expect(r.C).To(Equal(fmt.Sprintf("%ss%d", prefix, r.A)))
				k++
			}
		},
			table.Entry("v2", "end2end_udf_transformer_kafka_with_filter.yml"),
			table.Entry("v3", "end2end_udf_transformer_kafka_with_filter_v3.yml"),
		)

		table.DescribeTable("simple update", func(file string) {
			oldCount := 20
			for i := 0; i < oldCount; i++ {
				testhelper.AssertQueryRuns(testDB, fmt.Sprintf(`insert into %s values(%d,%d,%d,'f%d');`, testTable, i, i, i, i))
			}

			count := 91
			messages := make([]string, count)
			for i := 0; i < count; i++ {
				messages[i] = fmt.Sprintf("%d|%d|s%d", i, i+1, i)
			}
			testutil.WriteToTopic(messages, kafkaBrokers, testTopic, 0, 0, true)

			configFile := testutil.GetTestDataPath(file)
			_, output, err := testutil.GpsscliLoad(suiteContext, configFile)
			fmt.Println(string(output))
			Expect(err).NotTo(HaveOccurred())

			var result []struct {
				A  int
				B  int
				AB int
				C  string
			}
			err = testDB.Select(&result, fmt.Sprintf("SELECT * FROM %s ORDER BY A", testTable))
			Expect(err).NotTo(HaveOccurred())
			Expect(len(result)).To(Equal(oldCount))

			base := 10
			for i := 0; i < oldCount; i++ {
				r := result[i]
				Expect(r.A).To(Equal(i))
				//// B and AB are updated
				Expect(r.B).To(Equal(i + 1))
				Expect(r.AB).To(Equal(i + i + 1 + base))
				//// C is not updated
				Expect(r.C).To(Equal(fmt.Sprintf("f%d", r.A)))
			}
		},
			table.Entry("v2", "end2end_udf_transformer_kafka_update.yml"),
			table.Entry("v3", "end2end_udf_transformer_kafka_update_v3.yml"),
		)

		table.DescribeTable("simple update,but match column is not contained in udf returned columns", func(file string) {
			testhelper.AssertQueryRuns(testDB, "drop function if exists simple_sum(anyelement,json);")
			simpleSum := `
				CREATE OR REPLACE FUNCTION simple_sum(o anyelement,properties json) RETURNS table(ab int,c text) AS $$
					SELECT $1.c0+$1.c1+($2->>'base')::int,($2->>'prefix')::text||$1.c2
				$$ LANGUAGE sql;`
			testhelper.AssertQueryRuns(testDB, simpleSum)
			defer func() {
				testhelper.AssertQueryRuns(testDB, "drop function if exists simple_sum(anyelement,json);")
			}()

			// input columns: c0,c1,c2,a,b
			// mapping: ab
			// match: a
			// update: b,ab
			oldCount := 20
			for i := 0; i < oldCount; i++ {
				// a|b|ab|c
				// 0,0,0,f0
				testhelper.AssertQueryRuns(testDB, fmt.Sprintf(`insert into %s values(%d,%d,%d,'f%d');`, testTable, i, i, i, i))
			}

			count := 91
			messages := make([]string, count)
			for i := 0; i < count; i++ {
				// c0|c1|c2|a|b
				messages[i] = fmt.Sprintf("%d|%d|s%d|%d|%d", i, i+1, i, i, i+11)
			}
			testutil.WriteToTopic(messages, kafkaBrokers, testTopic, 0, 0, true)

			configFile := testutil.GetTestDataPath(file)
			_, output, err := testutil.GpsscliLoad(suiteContext, configFile)
			fmt.Println(string(output))
			Expect(err).NotTo(HaveOccurred())

			var result []struct {
				A  int
				B  int
				AB int
				C  string
			}
			err = testDB.Select(&result, fmt.Sprintf("SELECT * FROM %s ORDER BY A", testTable))
			Expect(err).NotTo(HaveOccurred())
			Expect(len(result)).To(Equal(oldCount))

			base := 10
			for i := 0; i < oldCount; i++ {
				r := result[i]
				fmt.Println(r.A, r.B, r.AB, r.C)
				Expect(r.A).To(Equal(i))
				//// B and AB are updated
				// B is updated using input.B directly
				Expect(r.B).To(Equal(i + 11))
				// AB is updated using simple_sum() returned column
				Expect(r.AB).To(Equal(i + i + 1 + base))
				//// C is not updated
				Expect(r.C).To(Equal(fmt.Sprintf("f%d", r.A)))
			}
		},
			table.Entry("v2", "end2end_udf_transformer_kafka_update2.yml"),
			table.Entry("v3", "end2end_udf_transformer_kafka_update2_v3.yml"),
		)

		table.DescribeTable("simple merge", func(file string) {
			oldCount := 20
			for i := 0; i < oldCount; i++ {
				testhelper.AssertQueryRuns(testDB, fmt.Sprintf(`insert into %s values(%d,%d,%d,'f%d');`, testTable, i, i, i, i))
			}

			count := 91
			messages := make([]string, count)
			for i := 0; i < count; i++ {
				messages[i] = fmt.Sprintf("%d|%d|s%d", i, i+1, i)
			}
			testutil.WriteToTopic(messages, kafkaBrokers, testTopic, 0, 0, true)

			configFile := testutil.GetTestDataPath(file)
			_, output, err := testutil.GpsscliLoad(suiteContext, configFile)
			fmt.Println(string(output))
			Expect(err).NotTo(HaveOccurred())

			var result []struct {
				A  int
				B  int
				AB int
				C  string
			}
			err = testDB.Select(&result, fmt.Sprintf("SELECT * FROM %s ORDER BY A", testTable))
			Expect(err).NotTo(HaveOccurred())
			Expect(len(result)).To(Equal(count))

			base := 10
			prefix := "p_"
			for i := 0; i < count; i++ {
				r := result[i]
				Expect(r.A).To(Equal(i))
				if i < oldCount {
					// B and AB are updated
					Expect(r.B).To(Equal(i + 1))
					Expect(r.AB).To(Equal(r.A + r.B + base))
					// C is not updated
					Expect(r.C).To(Equal(fmt.Sprintf("f%d", r.A)))
				} else {
					Expect(r.B).To(Equal(i + 1))
					Expect(r.AB).To(Equal(r.A + r.B + base))
					Expect(r.C).To(Equal(fmt.Sprintf("%ss%d", prefix, r.A)))
				}
			}
		},
			table.Entry("v2", "end2end_udf_transformer_kafka_merge.yml"),
			table.Entry("v3", "end2end_udf_transformer_kafka_merge_v3.yml"),
		)

		table.DescribeTable("multi outputs", func(file string) {
			testhelper.AssertQueryRuns(testDB, "DROP TABLE if exists tbl_transformer_test2;")
			testhelper.AssertQueryRuns(testDB, "CREATE TABLE tbl_transformer_test2(m int,n int,mn int,w text);")
			testhelper.AssertQueryRuns(testDB, "drop function if exists simple_multi(anyelement,json);")
			simpleAdd := `
				CREATE OR REPLACE FUNCTION simple_multi(o anyelement,properties json) RETURNS table(m int,n int,mn int,w text) AS $$
					SELECT $1.c0,$1.c1,$1.c0*$1.c1*($2->>'base')::int,($2->>'prefix')::text||$1.c2
				$$ LANGUAGE sql;`
			testhelper.AssertQueryRuns(testDB, simpleAdd)
			defer func() {
				testhelper.AssertQueryRuns(testDB, "drop function if exists simple_multi(anyelement,json);")
				testhelper.AssertQueryRuns(testDB, "DROP TABLE if exists tbl_transformer_test2;")
			}()
			count := 91
			messages := make([]string, count)
			for i := 0; i < count; i++ {
				messages[i] = fmt.Sprintf("%d|%d|s%d", i, i+1, i)
			}
			testutil.WriteToTopic(messages, kafkaBrokers, testTopic, 0, 0, true)

			configFile := testutil.GetTestDataPath(file)
			_, output, err := testutil.GpsscliLoad(suiteContext, configFile)
			fmt.Println(string(output))
			Expect(err).NotTo(HaveOccurred())

			var result []struct {
				A  int
				B  int
				AB int
				C  string
			}
			err = testDB.Select(&result, fmt.Sprintf("SELECT * FROM %s ORDER BY A", testTable))
			Expect(err).NotTo(HaveOccurred())
			Expect(len(result)).To(Equal(count))

			base := 10
			prefix := "p_"
			for i := 0; i < count; i++ {
				r := result[i]
				Expect(r.A).To(Equal(i))
				Expect(r.B).To(Equal(i + 1))
				Expect(r.AB).To(Equal(r.A + r.B + base))
				Expect(r.C).To(Equal(fmt.Sprintf("%ss%d", prefix, r.A)))
			}

			var result2 []struct {
				M  int
				N  int
				MN int
				W  string
			}
			err = testDB.Select(&result2, fmt.Sprintf("SELECT * FROM %s ORDER BY M", "tbl_transformer_test2"))
			Expect(err).NotTo(HaveOccurred())
			Expect(len(result2)).To(Equal(count))

			base = 10
			prefix = "p2_"
			for i := 0; i < count; i++ {
				r := result2[i]
				Expect(r.M).To(Equal(i))
				Expect(r.N).To(Equal(i + 1))
				Expect(r.MN).To(Equal(r.M * r.N * base))
				Expect(r.W).To(Equal(fmt.Sprintf("%ss%d", prefix, r.M)))
			}
		},
			table.Entry("v2", "end2end_udf_transformer_kafka_multi_outputs.yml"),
			table.Entry("v3", "end2end_udf_transformer_kafka_multi_outputs_v3.yml"),
		)

		table.DescribeTable("transform one row to multi rows", func(file string) {
			testhelper.AssertQueryRuns(testDB, "DROP TABLE if exists tbl_transformer_test2;")
			testhelper.AssertQueryRuns(testDB, "drop function if exists simple_multi(anyelement,json);")
			singleToMulti := `
				CREATE OR REPLACE FUNCTION simple_single_to_multi(o anyelement,properties json) RETURNS table(a int,b int,ab int,c text) AS $$
					BEGIN
					return query (
						(SELECT $1.c0,$1.c1,$1.c0+$1.c1+($2->>'base')::int,($2->>'prefix')::text||$1.c2) 
						union 
						(SELECT $1.c0+1000,$1.c1+1000,$1.c0+$1.c1+1000+($2->>'base')::int,($2->>'prefix')::text||$1.c2));
					END;
				$$ IMMUTABLE LANGUAGE plpgsql;`
			testhelper.AssertQueryRuns(testDB, singleToMulti)
			defer func() {
				testhelper.AssertQueryRuns(testDB, "drop function if exists simple_single_to_multi(anyelement,json);")
			}()
			count := 91
			messages := make([]string, count)
			for i := 0; i < count; i++ {
				messages[i] = fmt.Sprintf("%d|%d|s%d", i, i+1, i)
			}
			testutil.WriteToTopic(messages, kafkaBrokers, testTopic, 0, 0, true)

			configFile := testutil.GetTestDataPath(file)
			_, output, err := testutil.GpsscliLoad(suiteContext, configFile)
			fmt.Println(string(output))
			Expect(err).NotTo(HaveOccurred())

			var result []struct {
				A  int
				B  int
				AB int
				C  string
			}
			err = testDB.Select(&result, fmt.Sprintf("SELECT * FROM %s ORDER BY A", testTable))
			Expect(err).NotTo(HaveOccurred())
			Expect(len(result)).To(Equal(count * 2))

			base := 10
			prefix := "p_"
			for i := 0; i < count; i++ {
				r := result[i]
				Expect(r.A).To(Equal(i))
				Expect(r.B).To(Equal(i + 1))
				Expect(r.AB).To(Equal(r.A + r.B + base))
				Expect(r.C).To(Equal(fmt.Sprintf("%ss%d", prefix, r.A)))
			}
			for i := 0; i < count; i++ {
				r := result[i+count]
				Expect(r.A).To(Equal(i + 1000))
				Expect(r.B).To(Equal(i + 1 + 1000))
				Expect(r.AB).To(Equal(i + i + 1 + base + 1000))
				Expect(r.C).To(Equal(fmt.Sprintf("%ss%d", prefix, i)))
			}
		},
			table.Entry("v2", "end2end_udf_transformer_kafka_1_row_to_multi_rows.yml"),
			table.Entry("v3", "end2end_udf_transformer_kafka_1_row_to_multi_rows_v3.yml"),
		)
	})

	Describe("rabbitmq job udf transformer", func() {
		queue := "test-queue"
		stream := "test-stream"
		testTable := "tbl_transformer_test"
		BeforeEach(func() {
			if !testutil.SupportRabbitMQ() {
				Skip("current os doesn't support rabbitmq job,skip rabbitmq tests...")
				return
			}
			testhelper.AssertQueryRuns(testDB, "DROP TABLE if exists tbl_transformer_test;")
			testhelper.AssertQueryRuns(testDB, "CREATE TABLE tbl_transformer_test(a int,b int,ab int,c text);")
			if testutil.SupportFunctionArgName(testDB) {
				simpleAdd := `
				CREATE OR REPLACE FUNCTION simple_add(o anyelement,properties json) RETURNS table(a int,b int,ab int,c text) AS $$
					SELECT o.c0,o.c1,o.c0+o.c1+(properties->>'base')::int,(properties->>'prefix')::text||o.c2
				$$ LANGUAGE sql;`
				testhelper.AssertQueryRuns(testDB, simpleAdd)
			} else {
				// gpdb5 doesn't support arg name
				simpleAdd := `
				CREATE OR REPLACE FUNCTION simple_add(o anyelement,properties json) RETURNS table(a int,b int,ab int,c text) AS $$
					SELECT $1.c0,$1.c1,$1.c0+$1.c1+($2->>'base')::int,($2->>'prefix')::text||$1.c2
				$$ LANGUAGE sql;`
				testhelper.AssertQueryRuns(testDB, simpleAdd)
			}
			fmt.Println("start to create test queue")
			err := testutil.RabbitMQCreateQueue(amqpConnection, queue)
			Expect(err).ShouldNot(HaveOccurred())
			fmt.Println("create test queue success")

			fmt.Println("start to create test stream")
			err = testutil.RabbitMQCreateStream(streamEnvironment, stream)
			Expect(err).ShouldNot(HaveOccurred())
			fmt.Println("create test stream success")
		})
		AfterEach(func() {
			testhelper.AssertQueryRuns(testDB, "drop function if exists simple_add(anyelement,json);")
			testhelper.AssertQueryRuns(testDB, "DROP TABLE if exists tbl_transformer_test;")

			fmt.Println("start to delete test queue")
			err := testutil.RabbitMQDeleteQueue(amqpConnection, queue)
			Expect(err).To(BeNil())
			fmt.Println("delete test queue success")

			fmt.Println("start to delete test stream")
			err = testutil.RabbitMQDeleteStream(streamEnvironment, stream)
			Expect(err).NotTo(HaveOccurred())
			fmt.Println("delete test stream success")
			streamEnvironment.Close()
		})
		table.DescribeTable("rabbitmq queue job udf transformer", func(file string) {
			count := 91
			ch, err := amqpConnection.Channel()
			Expect(err).NotTo(HaveOccurred())
			defer ch.Close()
			for i := 0; i < count; i++ {
				body := fmt.Sprintf("%d|%d|s%d", i, i+1, i)
				err := ch.PublishWithContext(
					suiteContext,
					"",    // exchange
					queue, // routing key
					false, // mandatory
					false, // immediate
					amqp.Publishing{
						ContentType:   "text/plain",
						Body:          []byte(body),
						CorrelationId: fmt.Sprintf("correlationId-%d", i),
					})
				Expect(err).NotTo(HaveOccurred())
			}

			configFile := testutil.GetTestDataPath(file)
			_, output, err := testutil.GpsscliLoad(suiteContext, configFile)
			fmt.Println(string(output))
			Expect(err).NotTo(HaveOccurred())

			var result []struct {
				A  int
				B  int
				AB int
				C  string
			}
			err = testDB.Select(&result, fmt.Sprintf("SELECT * FROM %s ORDER BY A", testTable))
			Expect(err).NotTo(HaveOccurred())
			Expect(len(result)).To(Equal(count))

			base := 10
			prefix := "p_"
			for i := 0; i < count; i++ {
				r := result[i]
				Expect(r.A).To(Equal(i))
				Expect(r.B).To(Equal(i + 1))
				Expect(r.AB).To(Equal(r.A + r.B + base))
				Expect(r.C).To(Equal(fmt.Sprintf("%ss%d", prefix, r.A)))
			}
		},
			table.Entry("v2", "end2end_udf_transformer_rabbitmq_queue_simple.yml"),
			table.Entry("v3", "end2end_udf_transformer_rabbitmq_queue_simple_v3.yml"),
		)
		table.DescribeTable("rabbitmq stream job udf transformer", func(file string) {
			count := 91
			producer, err := streamEnvironment.NewProducer(stream, nil)
			Expect(err).NotTo(HaveOccurred())
			for i := 0; i < count; i++ {
				var message message.StreamMessage
				body := fmt.Sprintf("%d|%d|s%d", i, i+1, i)
				message = samqp.NewMessage([]byte(body))
				err = producer.Send(message)
				Expect(err).NotTo(HaveOccurred())
			}

			configFile := testutil.GetTestDataPath(file)
			_, output, err := testutil.GpsscliLoad(suiteContext, configFile)
			fmt.Println(string(output))
			Expect(err).NotTo(HaveOccurred())

			var result []struct {
				A  int
				B  int
				AB int
				C  string
			}
			err = testDB.Select(&result, fmt.Sprintf("SELECT * FROM %s ORDER BY A", testTable))
			Expect(err).NotTo(HaveOccurred())
			Expect(len(result)).To(Equal(count))

			base := 10
			prefix := "p_"
			for i := 0; i < count; i++ {
				r := result[i]
				Expect(r.A).To(Equal(i))
				Expect(r.B).To(Equal(i + 1))
				Expect(r.AB).To(Equal(r.A + r.B + base))
				Expect(r.C).To(Equal(fmt.Sprintf("%ss%d", prefix, r.A)))
			}
		},
			table.Entry("v2", "end2end_udf_transformer_rabbitmq_stream_simple.yml"),
			table.Entry("v3", "end2end_udf_transformer_rabbitmq_stream_simple_v3.yml"),
		)
	})
})
