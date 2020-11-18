package cli_test

import (
	"context"
	"io/ioutil"
	"time"

	. "github.com/onsi/ginkgo"
	"github.com/onsi/ginkgo/extensions/table"
	. "github.com/onsi/gomega"

	"github.com/pivotal/gp-stream-server/cmd/e2e/testutil"
	tutil "github.com/pivotal/gp-stream-server/cmd/e2e/testutil"
)

var _ = Describe("gpsscli convert tests", func() {
	var flag = testutil.EmptyFlag()
	var convertCtx = context.Background()
	var eachCtx context.Context
	var eachCanl context.CancelFunc

	table.DescribeTable("convert v1/v2", func(filename string, golden string, flag tutil.Flager) {
		eachCtx, eachCanl = context.WithTimeout(convertCtx, time.Minute)
		filename = tutil.GetTestDataPath(filename)
		golden = tutil.GetTestDataPath(golden)
		flag = tutil.WithArgument(flag, filename)
		got, err := tutil.RunCliConvert(eachCtx, flag)
		Expect(err).To(BeNil())
		expected, _ := ioutil.ReadFile(golden)
		Expect(string(got)).To(ContainSubstring(string(expected)))
		eachCanl()
	},
		table.Entry("v1 to v3", "v1_with_properties.yaml", "v1_with_properties.golden", flag),
		table.Entry("v2 to v3", "v2_with_properties.yaml", "v2_with_properties.golden", flag),
	)
})
