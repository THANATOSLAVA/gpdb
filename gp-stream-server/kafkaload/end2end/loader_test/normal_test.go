package load

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	. "github.com/pivotal/gp-stream-server/common/kafkaconfig"
	. "github.com/pivotal/gp-stream-server/kafkaload/end2end/test_utils"
	"github.com/pivotal/gp-stream-server/utils/testhelper"
)

var _ = Describe("kafkloader end to end integration tests", func() {
	Describe("kafka loader end_to_end runs successfully", func() {
		BeforeEach(func() {
			testhelper.AssertQueryRuns(TestdbConn.Connection(), "DROP TABLE IF EXISTS tbl_1_column_text;")
			DropHistoryTables(TestdbConn.Connection())
		})

		It("load a string from kafka into database", func() {
			testhelper.AssertQueryRuns(TestdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 TEXT);")
			message := "test string1"

			configFile := GetConfigPath("simple_correct.yml")
			config := ParseConfig(configFile)
			KafkaWriteMessages([]string{message}, config)

			Loader.KafkaLoaderEndEOF(configFile)
			result := make([]int, 0)
			TestdbConn.Connection().Select(&result, fmt.Sprintf("SELECT count(*) from tbl_1_column_text where c1 like '%%%s%%';", message))
			Expect(result[0]).To(Equal(1))
		})

		It("load a string from kafka into database, using password", func() {
			testhelper.AssertQueryRuns(TestdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 TEXT);")
			message := "test string1"

			configFile := GetConfigPath("simple_correct_password.yml")
			config := ParseConfig(configFile)
			KafkaWriteMessages([]string{message}, config)

			Loader.KafkaLoaderEndEOF(configFile)
			result := make([]int, 0)
			TestdbConn.Connection().Select(&result, fmt.Sprintf("SELECT count(*) from tbl_1_column_text where c1 like '%%%s%%';", message))
			Expect(result[0]).To(Equal(1))
		})

		It("load a csv message of various types from kafka into database", func() {
			c1 := "100000000000"
			c2 := "100000000000"
			c3 := "101010101010101"
			c4 := "01010101010"
			c5 := "true"
			c6 := `(3,4),(1,2)`
			c8 := "testchar10"
			c9 := "testvarchar20"
			c10 := `1:2:3:4:5:6:7:8/128`
			c11 := `<(1,2),3>`
			c12 := "2018-05-16"
			c13 := "5.03"
			c14 := "7.7"
			c15 := `ffff:1::/128`
			c16 := "100"
			c17 := `1 year 2 mons 3 days 04:05:06`
			c18 := `{"a":1, "b":"c"}`
			c19 := `[(1,2),(3,4)]`
			c20 := `12:34:56:78:9a:bc`
			c21 := `$92,233,720,368,547,758.07`
			c22 := `((1,2),(3,4),(5,6))`
			c23 := `(1,2)`
			c24 := `((1,2),(3,4),(5,6))`
			c25 := "3.22222"
			c26 := "1000000"
			c27 := "32767"
			c28 := "abcdefghijklmnopqrstuvwxyz"
			c29 := `04:05:06.789`
			c30 := `04:05:06+07`
			c31 := `2018-01-15 03:09:51.234567`
			c32 := `2018-05-16 03:03:26.141718-04`
			c33 := "a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a11"
			c34 := `<root></root>`
			message := ConvertToCsvString([]string{c1, c2, c3, c4, c5, c6, c8, c9, c10, c11, c12, c13, c14, c15, c16, c17, c18, c19, c20,
				c21, c22, c23, c24, c25, c26, c27, c28, c29, c30, c31, c32, c33, c34})

			// Remove new line at the end to avoid it being treated as two lines
			message = message[:len(message)-1]
			testhelper.AssertQueryRuns(TestdbConn.Connection(), "DROP TABLE IF EXISTS tbl_various_types;")
			DropHistoryTables(TestdbConn.Connection())
			// Create test table
			sql := `
			CREATE TABLE tbl_various_types(
				col1 BIGINT,
				col2 bigserial,
				col3 bit(15),
				col4 varbit(15),
				col5 bool,
				col6 box,
				col8 CHAR(10),
				col9 VARCHAR(20),
				col10 cidr,
				col11 circle,
				col12 DATE,
				col13 DECIMAL(8,2),
				col14 FLOAT,
				col15 inet,
				col16 INT,
				col17 INTERVAL(5),
				col18 json,
				col19 lseg,
				col20 macaddr,
				col21 money,
				col22 PATH,
				col23 point,
				col24 polygon,
				col25 REAL,
				col26 serial,
				col27 SMALLINT,
				col28 text,
				col29 TIME,
				col30 timetz,
				col31 TIMESTAMP,
				col32 timestamptz,
				col33 uuid,
				col34 xml);
			`
			testhelper.AssertQueryRuns(TestdbConn.Connection(), sql)

			// Parse config file
			configFile := GetConfigPath("end2end_test_various_types.yml")
			config := ParseConfig(configFile)

			// Write message to kafka
			KafkaWriteMessages([]string{message}, config)

			// Run gpkafkaload
			Loader.KafkaLoaderEndEOF(configFile)

			// Check result
			type ResultType struct {
				Col1  string
				Col2  string
				Col3  string
				Col4  string
				Col5  string
				Col6  string
				Col8  string
				Col9  string
				Col10 string
				Col11 string
				Col12 string
				Col13 string
				Col14 string
				Col15 string
				Col16 string
				Col17 string
				Col18 string
				Col19 string
				Col20 string
				Col21 string
				Col22 string
				Col23 string
				Col24 string
				Col25 string
				Col26 string
				Col27 string
				Col28 string
				Col29 string
				Col30 string
				Col31 string
				Col32 string
				Col33 string
				Col34 string
			}
			result := make([]ResultType, 0)

			sql = `SET TIME ZONE '-04';SELECT
			Col1::TEXT,
			Col2::TEXT,
			Col3::TEXT,
			Col4::TEXT,
			Col5::TEXT,
			Col6::TEXT,
			Col8::TEXT,
			Col9::TEXT,
			Col10::TEXT,
			Col11::TEXT,
			Col12::TEXT,
			Col13::TEXT,
			Col14::TEXT,
			Col15::TEXT,
			Col16::TEXT,
			Col17::TEXT,
			Col18::TEXT,
			Col19::TEXT,
			Col20::TEXT,
			Col21::TEXT,
			Col22::TEXT,
			Col23::TEXT,
			Col24::TEXT,
			Col25::TEXT,
			Col26::TEXT,
			Col27::TEXT,
			Col28::TEXT,
			Col29::TEXT,
			Col30::TEXT,
			Col31::TEXT,
			Col32::TEXT,
			Col33::TEXT,
			Col34::TEXT
			FROM tbl_various_types`
			if err := TestdbConn.Connection().Select(&result, sql); err != nil {
				Fail(fmt.Sprintf("Failed to execute SQL: %s. %v", sql, err))
			}

			Expect(len(result)).To(Equal(1))
			r := result[0]
			Expect(r.Col1).To(Equal(c1))
			Expect(r.Col2).To(Equal(c2))
			Expect(r.Col3).To(Equal(c3))
			Expect(r.Col4).To(Equal(c4))
			Expect(r.Col5).To(Equal(c5))
			Expect(r.Col6).To(Equal(c6))
			Expect(r.Col8).To(Equal(c8))
			Expect(r.Col9).To(Equal(c9))
			Expect(r.Col10).To(Equal(c10))
			Expect(r.Col11).To(Equal(c11))
			Expect(r.Col12).To(Equal(c12))
			Expect(r.Col13).To(Equal(c13))
			Expect(r.Col14).To(Equal(c14))
			Expect(r.Col15).To(Equal(c15))
			Expect(r.Col16).To(Equal(c16))
			Expect(r.Col17).To(Equal(c17))
			Expect(r.Col18).To(Equal(c18))
			Expect(r.Col19).To(Equal(c19))
			Expect(r.Col20).To(Equal(c20))
			Expect(r.Col21).To(Equal(c21))
			Expect(r.Col22).To(Equal(c22))
			Expect(r.Col23).To(Equal(c23))
			Expect(r.Col24).To(Equal(c24))
			Expect(r.Col25).To(Equal(c25))
			Expect(r.Col26).To(Equal(c26))
			Expect(r.Col27).To(Equal(c27))
			Expect(r.Col28).To(Equal(c28))
			Expect(r.Col29).To(Equal(c29))
			Expect(r.Col30).To(Equal(c30))
			Expect(r.Col31).To(Equal(c31))
			Expect(r.Col32).To(Equal(c32))
			Expect(r.Col33).To(Equal(c33))
			Expect(r.Col34).To(Equal(c34))
		})
	})

	Describe("gpkafkaload runs multiple batches", func() {
		BeforeEach(func() {
			testhelper.AssertQueryRuns(TestdbConn.Connection(), "DROP TABLE IF EXISTS tbl_1_column_text;")
			DropHistoryTables(TestdbConn.Connection())
		})

		It("gpkafkaload can load multiple lines of data from kafka to GPDB", func() {
			numLines := 2500
			testString := "test string"

			testhelper.AssertQueryRuns(TestdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 TEXT);")

			configFile := GetConfigPath("simple_correct.yml")
			config := ParseConfig(configFile)

			messages := make([]string, numLines)
			for i := 0; i < numLines; i++ {
				messages[i] = fmt.Sprintf("%s: %d", testString, i)
			}
			KafkaWriteMessages(messages, config)

			_, err := Loader.KafkaLoaderEndEOF(configFile)
			Expect(err).Should(BeNil())

			result := make([]int, 0)
			TestdbConn.Connection().Select(&result, fmt.Sprintf("SELECT count(*) from tbl_1_column_text where c1 like '%%%s%%';", testString))
			Expect(result[0]).To(Equal(numLines))
		})
	})

	Describe("gpkafkaload loads data in batches, a batch of data is committed to database in one single transaction", func() {
		BeforeEach(func() {
			testhelper.AssertQueryRuns(TestdbConn.Connection(), "DROP TABLE IF EXISTS tbl_int_int;")
			DropHistoryTables(TestdbConn.Connection())
		})

		It("gpkafkaload commits a batch when the row size reaches 'max_row' in config", func() {
			numLines := 4000

			testhelper.AssertQueryRuns(TestdbConn.Connection(), "CREATE TABLE tbl_int_int(c1 int, c2 int);")

			configFile := GetConfigPath("end2end_test_max_row_1000_interval_0.yml")
			config := ParseConfig(configFile)

			messages := make([]string, numLines)
			for i := 0; i < numLines; i++ {
				// Use same value for the distribution key to make all data on the same segment.
				messages[i] = fmt.Sprintf("1, %d", i)
			}
			KafkaWriteMessages(messages, config)

			_, err := Loader.KafkaLoaderEndEOF(configFile)
			Expect(err).Should(BeNil())

			result := make([]int, 0)
			TestdbConn.Connection().Select(&result, "SELECT count(*) from tbl_int_int where c1 = 1")
			Expect(result[0]).To(Equal(numLines))

			// xmin is a hidden column represent the transation id of the insert query.
			// Data of each batch has different transation id.
			// Since all data will be on the same segment, number of distinct transation id is equal to number batches.
			sql := `select count(distinct(xmin::text)) from tbl_int_int group by gp_segment_id;`
			batchSize, _ := strconv.Atoi(config.Kafka.Commit.MaxRow)
			batchCount := (numLines-1)/batchSize + 1
			result = make([]int, 0)
			TestdbConn.Connection().Select(&result, sql)
			Expect(result[0]).To(Equal(batchCount))
		})

		PIt("gpkafkaload commits a batch when the reading time reaches 'interval' in config", func() {
			numLines := 5000
			interval := 100
			diff := 10

			testhelper.AssertQueryRuns(TestdbConn.Connection(), "CREATE TABLE tbl_int_int(c1 int, c2 int);")

			configFile := GetConfigPath("end2end_test_max_row_0_interval_100ms.yml")
			config := ParseConfig(configFile)

			messages := make([]string, numLines)
			for i := 0; i < numLines; i++ {
				// Use same value for the distribution key to make all data on the same segment.
				messages[i] = fmt.Sprintf("1, %d", i)
			}
			KafkaWriteMessages(messages, config)

			output, err := Loader.KafkaLoaderEndEOF(configFile, Verbose())
			Expect(err).Should(BeNil())

			outputLines := strings.Split(output, "\n")
			batchCnt := 0
			reg, _ := regexp.Compile("Batch flow read [0-9]+ rows in [0-9]+ ms")
			for _, out := range outputLines {
				str := reg.FindString(out)
				batchTime := 0
				batchRow := 0
				if str == "" {
					continue
				}

				fmt.Sscanf(str, "Batch flow read %d rows in %d ms", &batchRow, &batchTime)
				if batchRow > 0 {
					Expect(batchTime < interval+diff).To(BeTrue())
					batchCnt++
				}
			}

			result := make([]int, 0)
			TestdbConn.Connection().Select(&result, "SELECT count(*) from tbl_int_int where c1 = 1")
			Expect(result[0]).To(Equal(numLines))

			// xmin is a hidden column represent the transation id of the insert query.
			// Data of each batch has different transation id.
			// Since all data will be on the same segment, number of distinct transation id is equal to number batches.
			sql := `select count(distinct(xmin::text)) from tbl_int_int group by gp_segment_id;`
			result = make([]int, 0)
			TestdbConn.Connection().Select(&result, sql)
			Expect(result[0]).To(Equal(batchCnt))
		})
	})
})
