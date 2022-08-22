package testutil_test

import (
	"fmt"

	"github.com/pivotal/gp-stream-server/cmd/e2e/testutil"
)

func Example_all() {
	argument := "config.file"
	logDir := "~/tmp"
	debugPort := "6000"
	gpssHost := "fake-gpss-host"
	gpssPort := "5000"
	jobName := "jobx"
	tmsp := "fake-timestamp"
	gpfdistHost := "fake-gpfdist-host"
	gpfdistPort := "5001"
	gpssConfig := "gpss.json"
	coverFile := "/tmp/gpss/cover.profile"
	userName := "testAuth"
	userPassword := "authPwd"
	databaseName := "DB=testdb"

	var flag = testutil.EmptyFlag()
	flag = testutil.WithArgument(flag, argument)
	flag = testutil.WithVerbose(flag)
	flag = testutil.WithLogDir(flag, logDir)
	flag = testutil.WithDebugPort(flag, debugPort)
	flag = testutil.WithGpssHost(flag, gpssHost)
	flag = testutil.WithGpssPort(flag, gpssPort)
	flag = testutil.WithJobName(flag, jobName)
	flag = testutil.WithJobIDOnly(flag)
	flag = testutil.WithSkipExplain(flag)
	flag = testutil.WithQeof(flag)
	flag = testutil.WithForceResetEarliest(flag)
	flag = testutil.WithForceResetLatest(flag)
	flag = testutil.WithForceResetTimestamp(flag, tmsp)
	flag = testutil.WithPartition(flag)
	flag = testutil.WithGpfdistHost(flag, gpfdistHost)
	flag = testutil.WithGpfdistPort(flag, gpfdistPort)
	flag = testutil.WithForce(flag)
	flag = testutil.WithConfig(flag, gpssConfig)
	flag = testutil.WithAll(flag)
	flag = testutil.WithNoCheckCA(flag)
	flag = testutil.WithProperty(flag, databaseName)
	flag = testutil.WithClearJobStore(flag)
	flag = testutil.WithEditInPlace(flag)
	flag = testutil.WithShow(flag)
	flag = testutil.WithVersion(flag)
	flag = testutil.WithCsvLog(flag)
	flag = testutil.WithIncludeErrorProcess(flag)
	flag = testutil.WithColor(flag)
	flag = testutil.WithUserName(flag, userName)
	flag = testutil.WithPassword(flag, userPassword)
	flag = testutil.WithGpssArgsPrefix(flag)
	flag = testutil.WithTestCoverprofile(flag, coverFile) // see the output, there should be no prefix --gpss-args

	flags := flag.Strings()
	for i := 0; i < len(flags)/2; i++ {
		fmt.Println(flags[2*i], flags[2*i+1])
	}

	// output:
	// --gpss-args config.file
	// --gpss-args --verbose
	// --gpss-args --log-dir
	// --gpss-args ~/tmp
	// --gpss-args --debug-port
	// --gpss-args 6000
	// --gpss-args --gpss-host
	// --gpss-args fake-gpss-host
	// --gpss-args --gpss-port
	// --gpss-args 5000
	// --gpss-args --name
	// --gpss-args jobx
	// --gpss-args --id-only
	// --gpss-args --skip-explain
	// --gpss-args --quit-at-eof
	// --gpss-args --force-reset-earliest
	// --gpss-args --force-reset-latest
	// --gpss-args --force-reset-timestamp
	// --gpss-args fake-timestamp
	// --gpss-args --partition
	// --gpss-args --gpfdist-host
	// --gpss-args fake-gpfdist-host
	// --gpss-args --gpfdist-port
	// --gpss-args 5001
	// --gpss-args --force
	// --gpss-args --config
	// --gpss-args gpss.json
	// --gpss-args --all
	// --gpss-args --no-check-ca
	// --gpss-args --property
	// --gpss-args DB=testdb
	// --gpss-args --clear-job-store
	// --gpss-args --edit-in-place
	// --gpss-args --show
	// --gpss-args --version
	// --gpss-args --csv-log
	// --gpss-args --include-error-process
	// --gpss-args --color
	// --gpss-args --username
	// --gpss-args testAuth
	// --gpss-args --password
	// --gpss-args authPwd
	// --test.coverprofile /tmp/gpss/cover.profile
}

func Example() {
	gpssPort := "5000"
	debugPort := "6000"
	logDir := "~/tmp"
	jobName := "jobx"
	databaseName := "DB=testdb"
	var flag = testutil.EmptyFlag()
	flag = testutil.WithGpssPort(flag, gpssPort)
	flag = testutil.WithVerbose(flag)
	flag = testutil.WithDebugPort(flag, debugPort)
	flag = testutil.WithSkipExplain(flag)
	flag = testutil.WithQeof(flag)
	flag = testutil.WithLogDir(flag, logDir)
	flag = testutil.WithForceResetEarliest(flag)
	flag = testutil.WithJobName(flag, jobName)
	flag = testutil.WithEditInPlace(flag)
	flag = testutil.WithProperty(flag, databaseName)
	flag = testutil.WithShow(flag)
	fmt.Println(flag.Strings())
	// output:
	// [--gpss-port 5000 --verbose --debug-port 6000 --skip-explain --quit-at-eof --log-dir ~/tmp --force-reset-earliest --name jobx --edit-in-place --property DB=testdb --show]
}

func ExampleWithArgument() {
	gpssPort := "5000"
	jobName := "jobx"
	argument := "config.file"
	databaseName := "DB=testdb"
	var flag = testutil.EmptyFlag()
	flag = testutil.WithArgument(flag, argument)
	flag = testutil.WithGpssPort(flag, gpssPort)
	flag = testutil.WithVerbose(flag)
	flag = testutil.WithForceResetEarliest(flag)
	flag = testutil.WithJobName(flag, jobName)
	flag = testutil.WithProperty(flag, databaseName)
	fmt.Println(flag.Strings())
	// output:
	// [config.file --gpss-port 5000 --verbose --force-reset-earliest --name jobx --property DB=testdb]
}

func ExampleWithGpssArgsPrefix() {
	argument := "config.file"
	gpssPort := "5000"
	debugPort := "6000"
	logDir := "~/tmp"
	jobName := "jobx"
	databaseName := "DB=testdb"
	var flag = testutil.EmptyFlag()
	flag = testutil.WithArgument(flag, argument)
	flag = testutil.WithGpssPort(flag, gpssPort)
	flag = testutil.WithVerbose(flag)
	flag = testutil.WithDebugPort(flag, debugPort)
	flag = testutil.WithSkipExplain(flag)
	flag = testutil.WithQeof(flag)
	flag = testutil.WithLogDir(flag, logDir)
	flag = testutil.WithForceResetEarliest(flag)
	flag = testutil.WithJobName(flag, jobName)
	flag = testutil.WithProperty(flag, databaseName)
	flag = testutil.WithGpssArgsPrefix(flag)
	fmt.Println(flag.Strings())
	// output:
	// [--gpss-args config.file --gpss-args --gpss-port --gpss-args 5000 --gpss-args --verbose --gpss-args --debug-port --gpss-args 6000 --gpss-args --skip-explain --gpss-args --quit-at-eof --gpss-args --log-dir --gpss-args ~/tmp --gpss-args --force-reset-earliest --gpss-args --name --gpss-args jobx --gpss-args --property --gpss-args DB=testdb]
}

func ExampleWithTestCoverprofile() {
	argument := "config.file"
	gpssPort := "5000"
	jobName := "jobx"
	databaseName := "DB=testdb"
	var flag = testutil.EmptyFlag()
	flag = testutil.WithArgument(flag, argument)
	flag = testutil.WithGpssPort(flag, gpssPort)
	flag = testutil.WithVerbose(flag)
	flag = testutil.WithForceResetEarliest(flag)
	flag = testutil.WithJobName(flag, jobName)
	flag = testutil.WithProperty(flag, databaseName)
	flag = testutil.WithTestCoverprofile(flag, "")
	fmt.Println(flag.Strings())
	// output:
	// [config.file --gpss-port 5000 --verbose --force-reset-earliest --name jobx --property DB=testdb --test.coverprofile /tmp/cover.profile]
}

func Example_combineFalger() {
	gpssPort := "5000"
	jobName := "jobx"
	argument := "config.file"
	databaseName := "DB=testdb"
	var flag = testutil.EmptyFlag()
	flag = testutil.WithArgument(flag, argument)
	flag = testutil.WithGpssPort(flag, gpssPort)
	flag = testutil.WithVerbose(flag)
	flag = testutil.WithJobName(flag, jobName)
	flag = testutil.WithProperty(flag, databaseName)
	var pre = testutil.EmptyFlag()
	pre = testutil.WithForceResetEarliest(pre)
	flag = testutil.CombineFlagers(pre, flag)
	fmt.Println(flag.Strings())
	// output:
	// [--force-reset-earliest config.file --gpss-port 5000 --verbose --name jobx --property DB=testdb]
}
