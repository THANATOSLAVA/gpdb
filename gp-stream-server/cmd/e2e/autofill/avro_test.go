package autofill_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"os"

	. "github.com/onsi/ginkgo"
	"github.com/onsi/ginkgo/extensions/table"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/cmd/e2e/testutil"
	utils "github.com/pivotal/gp-stream-server/kafkaload/end2end/test_utils"
	"github.com/pivotal/gp-stream-server/utils/schemaregistry"
	"github.com/pivotal/gp-stream-server/utils/testhelper"
)

var _ = Describe("autofill kafka job config file test", func() {
	Describe("autofill kafka job with avro format", func() {
		BeforeEach(func() {
			testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS employee;")
			testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS employee2;")
			createTableSQL := `create table employee(
    			empid varchar, 
    			lastname varchar,
    			firstname varchar,
    			commshonly int,
    			salary decimal,
    			salary0 decimal,
    			salary1 decimal,
    			rate decimal, 
    			hsalary decimal,
    			op varchar,
    			ts_ms timestamptz,
    			source_db varchar,
    			source_name varchar,
    			source_ts_ms timestamptz,
    			deleted varchar,
    			dbport varchar);`
			testhelper.AssertQueryRuns(testdb, createTableSQL)

			createTableSQL2 := `create table employee2(
    			empid2 varchar, 
    			lastname2 varchar,
    			firstname2 varchar,
    			commshonly2 int,
    			salary2 decimal,
    			rate2 decimal, 
    			hsalary2 decimal,
    			op2 varchar,
    			ts_ms2 timestamptz,
    			source_db2 varchar,
    			source_name2 varchar,
    			source_ts_ms2 timestamptz,
    			deleted2 varchar,
    			dbport2 varchar);`
			testhelper.AssertQueryRuns(testdb, createTableSQL2)
			testutil.DropKafkaHistoryTables(testdb)
		})

		table.DescribeTable("autofill kafka job with avro format",
			func(caseName string, registry string, needProduceMessage bool) {
				var (
					topic                   = "test"
					httpsRegistry           = "https://localhost:8082"
					httpsClientAuthRegistry = "https://localhost:8083"
				)
				sourceFile := testutil.GetTestDataPath(caseName + ".yml")
				targetFile := testutil.GetTestDataPath(caseName + ".golden")
				target, err := os.ReadFile(targetFile)
				Expect(err).To(Succeed())

				var schemaId uint32
				if len(registry) > 0 {
					schemaFile := testutil.GetTestDataPath(caseName + ".avsc")
					var (
						ca   string
						cert string
						key  string
					)
					if registry == httpsRegistry || registry == httpsClientAuthRegistry {
						// prepare certs
						ca = fmt.Sprintf("/tmp/%s.ca.crt", caseName)
						err = testutil.CopyFile(testutil.GetPath("cert/schema-registry/ca.crt"), ca)
						Expect(err).To(Succeed())
						defer os.Remove(ca)
						if registry == httpsClientAuthRegistry {
							cert = fmt.Sprintf("/tmp/%s.client.crt", caseName)
							key = fmt.Sprintf("/tmp/%s.client.key", caseName)
							err = testutil.CopyFile(testutil.GetPath("cert/schema-registry/localhostca.crt"), cert)
							Expect(err).To(Succeed())
							defer os.Remove(cert)

							err = testutil.CopyFile(testutil.GetPath("cert/schema-registry/localhostca.key"), key)
							Expect(err).To(Succeed())
							defer os.Remove(key)
						}
					}
					schemaId = registerSchema(registry, schemaFile, topic, ca, cert, key)
				} else {
					// copy the schema file to /tmp/<case>.avsc
					schemaFile := testutil.GetTestDataPath(caseName + ".avsc")
					targetSchemaFile := fmt.Sprintf("/tmp/%s.avsc", caseName)
					err = testutil.CopyFile(schemaFile, targetSchemaFile)
					Expect(err).To(Succeed())
					defer os.Remove(targetSchemaFile)
				}

				if needProduceMessage {
					dataFile := testutil.GetTestDataPath(fmt.Sprintf("%s.avro", caseName))
					data, err := os.ReadFile(dataFile)
					Expect(err).To(Succeed())

					data = fitSchemaRegistry(schemaId, data)
					utils.WriteBinaryToTopic([][]byte{data}, brokers, topic, 0, 0)
					defer testutil.TruncateTopic(brokers, topic, []int32{0})
				}

				flag := testutil.EmptyFlag()
				flag = testutil.WithArgument(flag, sourceFile)
				got, err := testutil.RunCliAutofill(totalCtx, flag)
				Expect(err).To(Succeed())
				if string(got) != string(target) {
					err = os.WriteFile(fmt.Sprintf("/tmp/%s.got", caseName), got, 0644)
					Expect(err).To(Succeed())
				}
				Expect(string(got)).To(Equal(string(target)))
			},
			table.Entry("schema registry no message v2", "end2end_autofill_avro_schema_registry_no_message_v2", "http://gpadmin:changeme@localhost:8081", false),
			table.Entry("schema registry with message v2", "end2end_autofill_avro_schema_registry_with_message_v2", "http://gpadmin:changeme@localhost:8081", true),
			table.Entry("schema on gpdb v2", "end2end_autofill_avro_schema_on_gpdb_v2", "", false),
			table.Entry("schema on gpdb v3", "end2end_autofill_avro_schema_on_gpdb_v3", "", false),
			table.Entry("schema registry with ca v2", "end2end_autofill_avro_schema_registry_ca_v2", "https://localhost:8082", false),
			table.Entry("schema registry with ca/cert/key v2", "end2end_autofill_avro_schema_registry_ca_cert_key_v2", "https://localhost:8083", false),
			// in this case, we also provide a predefined mapping expression: (Value->>'salary')::NUMERIC + 100,
			// it should not be replaced by autofill
			table.Entry("multi outputs", "end2end_autofill_avro_multi_outputs_v2", "", false),
		)
	})
})

func registerSchema(schemaRegistryURL, schemaFile, topic, ca, cert, key string) uint32 {
	sr, err := schemaregistry.New(schemaRegistryURL,
		schemaregistry.WithCA(ca),
		schemaregistry.WithCert(cert),
		schemaregistry.WithKey(key),
	)
	Expect(err).To(Succeed())
	id, err := sr.RegisterSchemaFile(context.Background(), fmt.Sprintf("%s-value", topic), schemaFile)
	Expect(err).To(Succeed())
	return id
}

func fitSchemaRegistry(schemaId uint32, source []byte) []byte {
	fmt.Println("schema id:", schemaId)
	target := []byte{0}
	buf := new(bytes.Buffer)
	err := binary.Write(buf, binary.BigEndian, schemaId)
	Expect(err).To(Succeed())
	target = append(target, buf.Bytes()...)
	target = append(target, source...)
	return target
}
