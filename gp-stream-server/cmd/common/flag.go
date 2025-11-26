package common

// FlagName represents the flag name of commands
// if a new flag is added, then the new flag name should be add here
type FlagName int

// the comment is the flag name
//
//go:generate stringer -type FlagName -linecomment -output flag_string.go
const (
	FlagNameVerbose             FlagName = iota // verbose
	FlagNameLogDir                              // log-dir
	FlagNameDebugPort                           // debug-port
	FlagNameGpssHost                            // gpss-host
	FlagNameGpssPort                            // gpss-port
	FlagNameJobName                             // name
	FlagNameJobIDOnly                           // id-only
	FlagNameQeof                                // quit-at-eof
	FlagNameForceResetEarliest                  // force-reset-earliest
	FlagNameForceResetLatest                    // force-reset-latest
	FlagNameForceResetTimestamp                 // force-reset-timestamp
	FlagNamePartition                           // partition
	FlagNameGpfdistHost                         // gpfdist-host
	FlagNameGpfdistPort                         // gpfdist-port
	FlagNameForce                               // force
	FlagNameConfig                              // config
	FlagNameAll                                 // all
	FlagNameNoCheckCA                           // no-check-ca
	FlagNameProperty                            // property
	FlagNameClearJobStore                       // clear-job-store
	FlagNameEditInPlace                         // edit-in-place
	FlagNameShow                                // show
	FlagNameVersion                             // version
	FlagNameCSVLog                              // csv-log
	FlagNameColor                               // color
	FlagNameIncludeErrorProcess                 // include-error-process
	FlagNameUserName                            // username
	FlagNamePassword                            // password
	FlagNameSkipExplain                         // skip-explain
	FlagNameDaemon                              // daemon
	FlagNameScrolling                           // scrolling
)

// how to add a new flag ?
// for example: add a flag called FlagNameNewOne
// 1. add a const value after the last const FlagNameXXX
// 2. add a line comment "flag-name" for FlagNameNewOne
// 	and it should be sth like this:
// 	FlagNameNewOne // flag-name
// 3. run go generate in terminal(install go tool stringer if you don't have)
// 4. use the flag in your command
// 5. don't forget to add test function in cmd/e2e/testutil
