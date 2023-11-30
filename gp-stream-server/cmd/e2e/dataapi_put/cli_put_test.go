package cli_put_test

import (
	"context"
	"encoding/json"
	"os"
	"time"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/cmd/e2e/testutil"
	"github.com/pivotal/gp-stream-server/common"
	dataapiutil "github.com/pivotal/gp-stream-server/utils/dataapi"
)

var _ = Describe("gpsscli put job tests", func() {
	var ctx context.Context
	var cancelFunc context.CancelFunc

	AfterEach(func() {
		cancelFunc()
	})

	It("gpsscli put small csv data file", func() {
		ctx, cancelFunc = context.WithTimeout(context.Background(), 1*time.Minute)
		testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS testput0;")
		testutil.AssertQueryRuns(testdb, "CREATE TABLE testput0(a TEXT, b TEXT);")
		configFile := testutil.GetTestDataPath("put_csv_file_small.yml")
		// generate csv file
		csvFile := testutil.GetTestDataPath("test_csv_small.csv")
		var dataPattern = []string{"a", "b"}
		err := generateCsvData(csvFile, dataPattern, 100)
		Expect(err).To(BeNil())
		// modify file path
		c, err := dataapiutil.GetConfig(configFile)
		Expect(err).To(BeNil())
		c.WriteParam.SplitFileOption.FilePath = csvFile
		confJson, err := json.MarshalIndent(c, "", "    ")
		Expect(err).To(BeNil())
		err = os.WriteFile(configFile, confJson, 0644)
		Expect(err).To(BeNil())
		output, err := testutil.RunCliPut(ctx, testutil.WithArgument(testutil.EmptyFlag(), configFile))
		Expect(err).To(BeNil(), string(output))
	})
	It("gpsscli put invalid gpdb host, cancel when timeout", func() {
		ctx, cancelFunc = context.WithTimeout(context.Background(), 1*time.Minute)
		testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS testput0;")
		testutil.AssertQueryRuns(testdb, "CREATE TABLE testput0(a TEXT, b TEXT);")
		configFile := testutil.GetTestDataPath("put_csv_file_invalid_gpdb.json")
		output, _ := testutil.RunCliPut(ctx, testutil.WithArgument(testutil.EmptyFlag(), configFile))
		Expect(string(output)).To(ContainSubstring("failed to connect to gpdb: timeout"))
	})
	It("gpsscli put test with various csv content", func() {
		ctx, cancelFunc = context.WithTimeout(context.Background(), 1*time.Minute)
		testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS testput0;")
		testutil.AssertQueryRuns(testdb, "CREATE TABLE testput0(a TEXT, b TEXT);")
		configFile := testutil.GetTestDataPath("put_csv_file_small.yml")
		// generate csv file
		csvFile := testutil.GetTestDataPath("test_csv_small_quote.csv")
		var dataPattern = []string{"aaaaaa\naaaaaa", `"bbbbbbbbbbb"
			a,"b1,
			b2\\"
			a,"b1,
			b2"
			a,"b1,
			b2'"
			a1111111,"b1,
			b2"`}
		err := generateCsvData(csvFile, dataPattern, 100)
		Expect(err).To(BeNil())
		// modify file path
		c, err := dataapiutil.GetConfig(configFile)
		Expect(err).To(BeNil())
		c.WriteParam.SplitFileOption.FilePath = csvFile
		confJson, err := json.MarshalIndent(c, "", "    ")
		Expect(err).To(BeNil())
		err = os.WriteFile(configFile, confJson, 0644)
		Expect(err).To(BeNil())
		output, err := testutil.RunCliPut(ctx, testutil.WithArgument(testutil.EmptyFlag(), configFile))
		Expect(err).To(BeNil(), string(output))
	})
	It("gpsscli put small csv data file, with authentication enabled", func() {
		ctx, cancelFunc = context.WithTimeout(context.Background(), 1*time.Minute)
		testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS testput2;")
		testutil.AssertQueryRuns(testdb, "CREATE TABLE testput2(a TEXT, b TEXT);")
		configFile := testutil.GetTestDataPath("put_csv_file_small_auth.yml")
		// generate csv file
		csvFile := testutil.GetTestDataPath("test_csv_small.csv")
		var dataPattern = []string{"a", "b"}
		err := generateCsvData(csvFile, dataPattern, 100)
		Expect(err).To(BeNil())
		// modify file path
		c, err := dataapiutil.GetConfig(configFile)
		Expect(err).To(BeNil())
		c.WriteParam.SplitFileOption.FilePath = csvFile
		confJson, err := json.MarshalIndent(c, "", "    ")
		Expect(err).To(BeNil())
		err = os.WriteFile(configFile, confJson, 0644)
		Expect(err).To(BeNil())
		// gpss server config json
		testutil.ShutdownGpssAndSaveCoverageProfile(gpsscmd)
		serverConfigFile := testutil.GetTestDataPath("gpss_dataapi_test_auth.json")
		var flag = testutil.EmptyFlag()
		testutil.WithConfig(flag, serverConfigFile)
		sconfig, err := common.GetConfig(serverConfigFile)
		if err != nil {
			Fail(err.Error())
		}
		gpsscmd, err = testutil.StartGpssServerWithConfigNoOutput(totalCtx, sconfig)
		Expect(err).To(BeNil())
		cliFlags := testutil.EmptyFlag()
		cliFlags = testutil.WithUserName(cliFlags, "dataapi")
		cliFlags = testutil.WithPassword(cliFlags, "666")
		cliFlags = testutil.WithArgument(cliFlags, configFile)
		output, err := testutil.RunCliPut(ctx, cliFlags)
		Expect(err).To(BeNil(), string(output))
	})
	It("gpsscli put large csv data file, error out when modify grpc message size smaller", func() {
		ctx, cancelFunc = context.WithTimeout(context.Background(), 1*time.Minute)
		testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS testput1;")
		testutil.AssertQueryRuns(testdb, "CREATE TABLE testput1(a TEXT, b TEXT);")
		configFile := testutil.GetTestDataPath("put_csv_file_large.yml")
		// generate csv file
		csvFile := testutil.GetTestDataPath("test_csv_large.csv")
		var dataPattern = []string{"a", "b"}
		err := generateCsvData(csvFile, dataPattern, 10000022)
		Expect(err).To(BeNil())
		// modify file path
		c, err := dataapiutil.GetConfig(configFile)
		Expect(err).To(BeNil())
		c.WriteParam.SplitFileOption.FilePath = csvFile
		confJson, err := json.MarshalIndent(c, "", "    ")
		Expect(err).To(BeNil())
		err = os.WriteFile(configFile, confJson, 0644)
		Expect(err).To(BeNil())
		//gpss server config json
		testutil.ShutdownGpssAndSaveCoverageProfile(gpsscmd)
		serverConfigFile := testutil.GetTestDataPath("gpss_dataapi_test.json")
		var flag = testutil.EmptyFlag()
		testutil.WithConfig(flag, serverConfigFile)
		sconfig, err := common.GetConfig(serverConfigFile)
		if err != nil {
			Fail(err.Error())
		}
		gpsscmd, err = testutil.StartGpssServerWithConfigNoOutput(totalCtx, sconfig)
		Expect(err).To(BeNil())
		output, err := testutil.RunCliPut(ctx, testutil.WithArgument(testutil.EmptyFlag(), configFile))
		Expect(err).NotTo(BeNil(), string(output))
		Expect(string(output)).To(ContainSubstring("grpc: received message larger than max"))
	})
	It("gpsscli put small csv data file, with quoted filed", func() {
		ctx, cancelFunc = context.WithTimeout(context.Background(), 1*time.Minute)
		testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS testput0;")
		testutil.AssertQueryRuns(testdb, "CREATE TABLE testput0(a TEXT, b TEXT);")
		configFile := testutil.GetTestDataPath("put_csv_file_small.yml")
		// generate csv file
		csvFile := testutil.GetTestDataPath("test_csv_small_quote.csv")
		var dataPattern = []string{"a", `b1
b2`}
		err := generateCsvData(csvFile, dataPattern, 100)
		Expect(err).To(BeNil())
		// modify file path
		c, err := dataapiutil.GetConfig(configFile)
		Expect(err).To(BeNil())
		c.WriteParam.SplitFileOption.FilePath = csvFile
		confJson, err := json.MarshalIndent(c, "", "    ")
		Expect(err).To(BeNil())
		err = os.WriteFile(configFile, confJson, 0644)
		Expect(err).To(BeNil())
		output, err := testutil.RunCliPut(ctx, testutil.WithArgument(testutil.EmptyFlag(), configFile))
		Expect(err).To(BeNil(), string(output))
	})
	It("gpsscli put small csv data file, with quoted filed and header", func() {
		ctx, cancelFunc = context.WithTimeout(context.Background(), 1*time.Minute)
		testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS testput3;")
		testutil.AssertQueryRuns(testdb, "CREATE TABLE testput3(a TEXT, b TEXT);")
		configFile := testutil.GetTestDataPath("put_csv_file_small_header.yml")
		// generate csv file
		csvFile := testutil.GetTestDataPath("test_csv_small_quote.csv")
		var dataPattern = []string{"a", `b1
b2`}
		err := generateCsvData(csvFile, dataPattern, 100)
		Expect(err).To(BeNil())
		// modify file path
		c, err := dataapiutil.GetConfig(configFile)
		Expect(err).To(BeNil())
		c.WriteParam.SplitFileOption.FilePath = csvFile
		confJson, err := json.MarshalIndent(c, "", "    ")
		Expect(err).To(BeNil())
		err = os.WriteFile(configFile, confJson, 0644)
		Expect(err).To(BeNil())
		output, err := testutil.RunCliPut(ctx, testutil.WithArgument(testutil.EmptyFlag(), configFile))
		Expect(err).To(BeNil(), string(output))
	})
	It("gpsscli put small csv data file, newline is CRLF", func() {
		ctx, cancelFunc = context.WithTimeout(context.Background(), 1*time.Minute)
		testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS testput7;")
		testutil.AssertQueryRuns(testdb, "CREATE TABLE testput7(a TEXT);")
		configFile := testutil.GetTestDataPath("put_csv_file_small_crlf.yml")
		// generate csv file
		csvFile := testutil.GetTestDataPath("test_csv_small_crlf.csv")
		file, err := os.Create(csvFile)
		Expect(err).To(BeNil())
		defer file.Close()
		_, err = file.Write([]byte("abc\r\nab\r\n"))
		Expect(err).To(BeNil())
		// modify file path
		c, err := dataapiutil.GetConfig(configFile)
		Expect(err).To(BeNil())
		c.WriteParam.SplitFileOption.FilePath = csvFile
		confJson, err := json.MarshalIndent(c, "", "    ")
		Expect(err).To(BeNil())
		err = os.WriteFile(configFile, confJson, 0644)
		Expect(err).To(BeNil())
		output, err := testutil.RunCliPut(ctx, testutil.WithArgument(testutil.EmptyFlag(), configFile))
		Expect(err).To(BeNil(), string(output))
	})
	It("gpsscli put small delimited text file", func() {
		ctx, cancelFunc = context.WithTimeout(context.Background(), 1*time.Minute)
		testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS testput4;")
		testutil.AssertQueryRuns(testdb, "CREATE TABLE testput4(a TEXT, b TEXT);")
		configFile := testutil.GetTestDataPath("put_delimited_file_small.yml")
		// generate text file
		textFile := testutil.GetTestDataPath("test_text_small.text")
		var dataPattern = []string{"testtext", "workfine"}
		err := generateCsvData(textFile, dataPattern, 1)
		Expect(err).To(BeNil())
		// modify file path
		c, err := dataapiutil.GetConfig(configFile)
		Expect(err).To(BeNil())
		c.WriteParam.SplitFileOption.FilePath = textFile
		confJson, err := json.MarshalIndent(c, "", "    ")
		Expect(err).To(BeNil())
		err = os.WriteFile(configFile, confJson, 0644)
		Expect(err).To(BeNil())
		output, err := testutil.RunCliPut(ctx, testutil.WithArgument(testutil.EmptyFlag(), configFile))
		Expect(err).To(BeNil(), string(output))
	})
	It("gpsscli put large delimited text file", func() {
		ctx, cancelFunc = context.WithTimeout(context.Background(), 1*time.Minute)
		testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS testput5;")
		testutil.AssertQueryRuns(testdb, "CREATE TABLE testput5(a TEXT, b TEXT);")
		configFile := testutil.GetTestDataPath("put_delimited_file_large.yml")
		// generate text file
		textFile := testutil.GetTestDataPath("test_text_large.text")
		var dataPattern = []string{"testtext,work"}
		err := generateCsvData(textFile, dataPattern, 1000000)
		Expect(err).To(BeNil())
		// modify file path
		c, err := dataapiutil.GetConfig(configFile)
		Expect(err).To(BeNil())
		c.WriteParam.SplitFileOption.FilePath = textFile
		confJson, err := json.MarshalIndent(c, "", "    ")
		Expect(err).To(BeNil())
		err = os.WriteFile(configFile, confJson, 0644)
		Expect(err).To(BeNil())
		output, err := testutil.RunCliPut(ctx, testutil.WithArgument(testutil.EmptyFlag(), configFile))
		Expect(err).To(BeNil(), string(output))
	})
	It("gpsscli put small delimited text file, server authentication set, but client not set", func() {
		ctx, cancelFunc = context.WithTimeout(context.Background(), 1*time.Minute)
		testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS testput6;")
		testutil.AssertQueryRuns(testdb, "CREATE TABLE testput6(a TEXT, b TEXT);")
		configFile := testutil.GetTestDataPath("put_delimited_file_small_noauth.yml")
		// generate text file
		textFile := testutil.GetTestDataPath("test_text_small.text")
		var dataPattern = []string{"testtext", "workfine"}
		err := generateCsvData(textFile, dataPattern, 1)
		Expect(err).To(BeNil())
		// modify file path
		c, err := dataapiutil.GetConfig(configFile)
		Expect(err).To(BeNil())
		c.WriteParam.SplitFileOption.FilePath = textFile
		confJson, err := json.MarshalIndent(c, "", "    ")
		Expect(err).To(BeNil())
		err = os.WriteFile(configFile, confJson, 0644)
		Expect(err).To(BeNil())
		// gpss server config json
		testutil.ShutdownGpssAndSaveCoverageProfile(gpsscmd)
		serverConfigFile := testutil.GetTestDataPath("gpss_dataapi_test_auth.json")
		var flag = testutil.EmptyFlag()
		testutil.WithConfig(flag, serverConfigFile)
		sconfig, err := common.GetConfig(serverConfigFile)
		if err != nil {
			Fail(err.Error())
		}
		gpsscmd, err = testutil.StartGpssServerWithConfigNoOutput(totalCtx, sconfig)
		Expect(err).To(BeNil())
		output, err := testutil.RunCliPut(ctx, testutil.WithArgument(testutil.EmptyFlag(), configFile))
		Expect(err).NotTo(BeNil(), string(output))
		Expect(string(output)).To(ContainSubstring("Authentication not set from client"))
	})
})
