package crossload

import (
	"fmt"
	"os"
	"os/exec"
	"path"
	"strings"

	utils "github.com/pivotal/gp-stream-server/kafkaload/end2end/test_utils"
	"github.com/pivotal/gp-stream-server/utils/testhelper"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/ginkgo/extensions/table"
	. "github.com/onsi/gomega"
)

func checkGpssVersion(version string, files ...string) {
	remotePath := fmt.Sprintf("/tmp/build/gpss-%s/bin", version)
	for _, file := range files {
		_, err := exec.Command("ssh", utils.GpssHost, path.Join(remotePath, file), "--version").CombinedOutput()
		Expect(err).Should(BeNil())
		//Expect(string(output)).To(ContainSubstring(version))
	}
}

func justOnceCheck(loadedRecordNum, ActualRecordNum int, version string) {
	Expect(loadedRecordNum).To(Equal(ActualRecordNum))
}

func writeKafkaMessage(configFile string, numLines int, content string) {
	config := utils.ParseConfigForTest(configFile)
	messages := make([]string, numLines)
	for i := 0; i < numLines; i++ {
		messages[i] = fmt.Sprintf("%s: %d", content, i)
	}
	utils.KafkaWriteMessages(messages, config)
}

func prepareWorkForLoading(gpssVersion string) {
	// prepare work
	// 1. pkill existed gpss
	// 2. install specific gpss formatter at gpdb
	// 3. start specific gpss
	// 4. get specific gpsscli binary from etl server to control server
	err := exec.Command("ssh", utils.GpssHost, "pkill", utils.GpssProgram).Run()
	Expect(err).Should(BeNil())
	checkGpssVersion(gpssVersion, "gpss", "gpsscli")
	InstallGpssFormatter(gpssVersion)
	StartGpssWithVersion(gpssVersion)
	gpsscliPath := fmt.Sprintf("/tmp/build/gpss-%s/bin/gpsscli", gpssVersion)
	err = exec.Command("scp", fmt.Sprintf("%v:%v", utils.GpssHost, gpsscliPath),
		utils.ProjectPath).Run()
	Expect(err).Should(BeNil())
	testhelper.AssertQueryRuns(utils.TestdbConn, "DROP EXTENSION IF EXISTS gpss;")
}

func loadingAndCheckResult(configFile string, version string, numLines int, content string, check func(int, int, string)) {
	_, err := utils.Loader.KafkaLoaderEndEOF(configFile, utils.RemoteGpss("etl"))
	Expect(err).Should(BeNil())
	result := make([]int, 0)
	err = utils.TestdbConn.Select(&result, fmt.Sprintf("SELECT count(*) from tbl_1_column_text where c1 like '%%%s%%';", content))
	Expect(err).Should(BeNil())
	check(result[0], numLines, version)
}

func singleVersionLoad(version string) {
	numLines := 2500
	testString := "test string"

	testhelper.AssertQueryRuns(utils.TestdbConn, "CREATE TABLE tbl_1_column_text(c1 TEXT);")
	configFile := utils.GetConfigPath("simple_correct_crossload.yml")
	prepareWorkForLoading(version)
	writeKafkaMessage(configFile, numLines, testString)
	loadingAndCheckResult(configFile, version, numLines, testString, justOnceCheck)
}

func upgradeVersionLoad(curVersion, nextVersion string, check func(int, int, string)) {
	numLines := 2500
	testString := "test string"

	testhelper.AssertQueryRuns(utils.TestdbConn, "CREATE TABLE tbl_1_column_text(c1 TEXT);")
	configFile := utils.GetConfigPath("simple_correct_crossload.yml")
	for index, version := range []string{curVersion, nextVersion} {
		prepareWorkForLoading(version)
		writeKafkaMessage(configFile, numLines, testString)
		loadingAndCheckResult(configFile, version, numLines*(index+1), testString, check)
	}
}

func formatterCrossLoad(preVersion, currentVersion string, check func(int, int, string)) {
	numLines := 2500
	testString := "test string"

	testhelper.AssertQueryRuns(utils.TestdbConn, "CREATE TABLE tbl_1_column_text(c1 TEXT);")
	configFile := utils.GetConfigPath("simple_correct_crossload.yml")

	prepareWorkForLoading(currentVersion)
	writeKafkaMessage(configFile, numLines, testString)

	//install previous formatter, gpss should fail
	testhelper.AssertQueryRuns(utils.TestdbConn, "DROP EXTENSION IF EXISTS gpss;")
	InstallGpssFormatter(preVersion)
	output, err := utils.Loader.KafkaLoaderEndEOF(configFile, utils.RemoteGpss("etl"))
	Expect(err).ShouldNot(BeNil())
	Expect(string(output)).To(ContainSubstring("Formatter check failed"))

	//install current formatter, gpss loads data successfully
	testhelper.AssertQueryRuns(utils.TestdbConn, "DROP EXTENSION IF EXISTS gpss;")
	InstallGpssFormatter(currentVersion)
	loadingAndCheckResult(configFile, currentVersion, numLines, testString, check)
}

func genTestEntries() (result []TableEntry) {
	versions := strings.Fields(strings.TrimSpace(os.Getenv("ORDERED_VERSIONS")))
	if len(versions) < 3 {
		Fail(fmt.Sprintf("orderedVersions [%v] size is less than 3", orderedVersions))
	}
	prevVersions, targetVersion := versions[:len(versions)-1], versions[len(versions)-1]
	for _, version := range prevVersions {
		result = append(result, TableEntry{
			Description: fmt.Sprintf("Upgrade testing from %v to %v", version, targetVersion),
			Parameters:  []interface{}{version, targetVersion, justOnceCheck},
		})
	}
	return
}

var _ = Describe("gpss upgrading test", func() {

	Describe("gpss single version test", func() {
		BeforeEach(func() {
			testhelper.AssertQueryRuns(utils.TestdbConn, "DROP TABLE IF EXISTS tbl_1_column_text;")
			utils.DropHistoryTables(utils.TestdbConn)
		})

		It("gpkafkaload can load multiple lines of data from kafka to GPDB with gpss current version", func() {
			singleVersionLoad(curVersion)
		})
	})

	Describe("gpss multi version upgrading test", func() {
		BeforeEach(func() {
			testhelper.AssertQueryRuns(utils.TestdbConn, "DROP TABLE IF EXISTS tbl_1_column_text;")
			utils.DropHistoryTables(utils.TestdbConn)
		})

		// Please be careful about the context(such as TestEntries) needed by table driven test
		// Those context should be ready before BeforeSuite API call, since the Describe code block
		// is running in advance.
		DescribeTable("crossload check",
			upgradeVersionLoad,
			genTestEntries()...,
		)

		DescribeTable("gpss formatter upgrading test",
			formatterCrossLoad,
			genTestEntries()...,
		)
	})
})
