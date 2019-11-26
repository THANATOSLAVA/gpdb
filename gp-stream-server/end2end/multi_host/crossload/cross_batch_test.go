package crossload

import (
	"fmt"
	"os/exec"
	"path"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	. "github.com/pivotal/gp-stream-server/kafkaload/end2end/test_utils"
	"github.com/pivotal/gp-stream-server/utils/testhelper"
)

var _ = Describe("gpss batch test", func() {
	Describe("gpkafkaload runs multiple batches", func() {
		BeforeEach(func() {
			testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS tbl_1_column_text;")
			DropHistoryTables(TestdbConn)
		})

		singleLoadTest := func(version string) {
			numLines := 2500
			testString := "test string"

			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_1_column_text(c1 TEXT);")

			configFile := GetConfigPath("simple_correct_crossload.yml")
			config := ParseConfigForTest(configFile)

			messages := make([]string, numLines)
			for i := 0; i < numLines; i++ {
				messages[i] = fmt.Sprintf("%s: %d", testString, i)
			}
			KafkaWriteMessages(messages, config)

			exec.Command("ssh", GpssHost, "pkill", GpssProgram).Run()
			InstallGpssFormatter(version)
			StartGpssWithVersion(version)
			gpsscliPath := fmt.Sprintf("/tmp/build/gpss-%s/bin/gpsscli", version)
			err := exec.Command("scp", fmt.Sprintf("%v:%v", GpssHost, gpsscliPath),
				path.Join(ProjectPath, "cli")).Run()
			Expect(err).Should(BeNil())
			_, err = Loader.KafkaLoaderEndEOF(configFile, RemoteGpss("etl"))
			Expect(err).Should(BeNil())

			result := make([]int, 0)
			TestdbConn.Select(&result, fmt.Sprintf("SELECT count(*) from tbl_1_column_text where c1 like '%%%s%%';", testString))
			Expect(result[0]).To(Equal(numLines))
		}

		It("gpkafkaload can load multiple lines of data from kafka to GPDB with gpss version 1.2.6", func() {
			singleLoadTest("1.2.6")
		})

		It("gpkafkaload can load multiple lines of data from kafka to GPDB with gpss version 1.3.0", func() {
			singleLoadTest("1.3.0")
		})

		crossLoadTest := func(curVersion, nextVersion string, check func(int, int, string)) {
			numLines := 2500
			testString := "test string"

			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_1_column_text(c1 TEXT);")

			configFile := GetConfigPath("simple_correct_crossload.yml")
			config := ParseConfigForTest(configFile)

			messages := make([]string, numLines)
			for i := 0; i < numLines; i++ {
				messages[i] = fmt.Sprintf("%s: %d", testString, i)
			}
			KafkaWriteMessages(messages, config)

			for _, version := range []string{curVersion, nextVersion} {
				//kill existed gpss progress if exist
				exec.Command("ssh", GpssHost, "pkill", GpssProgram).Run()
				InstallGpssFormatter(version)
				StartGpssWithVersion(version)
				gpsscliPath := fmt.Sprintf("/tmp/build/gpss-%s/bin/gpsscli", version)
				//copy gpsscli to control instance
				err := exec.Command("scp", fmt.Sprintf("%v:%v", GpssHost, gpsscliPath),
					path.Join(ProjectPath, "cli")).Run()
				Expect(err).Should(BeNil())
				_, err = Loader.KafkaLoaderEndEOF(configFile, RemoteGpss("etl"))
				Expect(err).Should(BeNil())
				result := make([]int, 0)
				TestdbConn.Select(&result, fmt.Sprintf("SELECT count(*) from tbl_1_column_text where c1 like '%%%s%%';", testString))
				check(result[0], numLines, version)
			}
		}

		It("gpss 1.2.6 load kafka data, then upgrade to gpss 1.3.0, it will load the duplicate data from earliest offset", func() {
			curVersion := "1.2.6"
			nextVersion := "1.3.0"
			crossCheck := func(loadedRecordNum, ActualRecordNum int, version string) {
				if version == curVersion {
					Expect(loadedRecordNum).To(Equal(ActualRecordNum))
				} else if version == nextVersion {
					Expect(loadedRecordNum).To(Equal(2 * ActualRecordNum))
				}
			}
			crossLoadTest(curVersion, nextVersion, crossCheck)
		})

		It("gpss 1.3.0 load kafka data, then downgrade to gpss 1.2.6, it will load the duplicate data from earliest offset", func() {
			curVersion := "1.3.0"
			nextVersion := "1.2.6"
			crossCheck := func(loadedRecordNum, ActualRecordNum int, version string) {
				if version == curVersion {
					Expect(loadedRecordNum).To(Equal(ActualRecordNum))
				} else if version == nextVersion {
					Expect(loadedRecordNum).To(Equal(2 * ActualRecordNum))
				}
			}
			crossLoadTest(curVersion, nextVersion, crossCheck)
		})

		It("gpss 1.3.0 load kafka data, then upgrade to gpss 1.3.0, it will not load the duplicate data", func() {
			curVersion := "1.3.0"
			nextVersion := "1.3.0"
			crossCheck := func(loadedRecordNum, ActualRecordNum int, version string) {
				Expect(loadedRecordNum).To(Equal(ActualRecordNum))
			}
			crossLoadTest(curVersion, nextVersion, crossCheck)
		})

		It("gpss 1.2.6 load kafka data, then upgrade to gpss 1.2.6, it will not load the duplicate data", func() {
			curVersion := "1.2.6"
			nextVersion := "1.2.6"
			crossCheck := func(loadedRecordNum, ActualRecordNum int, version string) {
				Expect(loadedRecordNum).To(Equal(ActualRecordNum))
			}
			crossLoadTest(curVersion, nextVersion, crossCheck)
		})
	})
})
