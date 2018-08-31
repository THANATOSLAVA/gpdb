package common

import (
	"github.com/greenplum-db/gp-common-go-libs/testhelper"
	. "github.com/onsi/ginkgo"
)

var _ = Describe("config test", func() {
	It("parse non exist yaml config file", func() {
		defer testhelper.ShouldPanicWithMessage("Failed to read config file")
		ParseConfig("non_exist")
	})

	It("invalid version", func() {
		defer testhelper.ShouldPanicWithMessage("Invalid version number")
		path := getConfigPath("config_test_invalid_version.yml")
		ParseConfig(path)
	})

	It("illegal version", func() {
		defer testhelper.ShouldPanicWithMessage("Failed to get config version")
		path := getConfigPath("config_test_illegal_version.yml")
		ParseConfig(path)
	})
})
