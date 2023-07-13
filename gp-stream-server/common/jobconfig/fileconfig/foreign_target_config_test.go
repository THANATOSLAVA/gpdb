package fileconfig

import (
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
)

var _ = Describe("config test", func() {
	It("parse correct yaml config file", func() {
		metadata := &shared.ConfigMetadata{Schema: "p"}
		schedule := &shared.ConfigSchedule{RetryInterval: "1s"}
		alert := &shared.ConfigAlert{Command: "echo hello"}
		config := &ForeignTargetJobConfig{
			Metadata: *metadata,
			Schedule: *schedule,
			Alert:    *alert,
			Inputs: []*shared.ConfigGreenplumInput{
				{
					Table:  "tbl_file_unload",
					Schema: "public",
					Mapping: shared.ColumnMappings([]shared.ColumnMap{
						{Name: "id", Expression: "id"},
						{Name: "name", Expression: "name"},
						{Name: "age", Expression: "age"},
					}),
					Filter: "id<5",
				},
				{
					Query: "select id,name,age from tbl_1",
				},
				{
					Query: "select id,name,age from tbl_2",
				},
			},
			Outputs: []ConfigOutput{
				{
					Target: ConfigFileTarget{URL: "/tmp/end2end_file_unload_single_table_to_single_csv.csv"},
					Content: &shared.CSVTargetDataFormat{
						Columns: []shared.Column{
							{Name: "id", Alias: "ID"},
							{Name: "name", Alias: "NAME"},
							{Name: "age", Alias: "AGE"},
						},
						Delimiter:  ",",
						Quote:      "'",
						NewLine:    "LF",
						Header:     true,
						ForceQuote: false,
					},
				},
				{
					Target: ConfigFileTarget{URL: "/tmp/end2end_file_unload_single_table_to_single_csv.json"},
					Content: &shared.JSONTargetDataFormat{
						Columns: []shared.Column{
							{Name: "id", Alias: "ID"},
							{Name: "name", Alias: "NAME"},
							{Name: "age", Alias: "AGE"},
						},
						IsJsonLines: true,
						NewLine:     "\n",
					},
				},
			},
		}
		Expect(func() { config.GetForeignInput() }).Should(Panic())
		Expect(func() { config.GetGreenplumOutput() }).Should(Panic())
		Expect(func() { config.GetGreenplumOutputs() }).Should(Panic())
		Expect(func() { config.GetConfigKeyByID(0) }).Should(Panic())
		Expect(config.GetMetadata()).To(Equal(metadata))
		Expect(config.GetSchedule()).To(Equal(schedule))
		Expect(config.GetAlert()).To(Equal(alert))
		Expect(config.GetConfigKey()).To(Equal("93dc2c34ef5040eccc6c97faf2bb5f5f"))
	})
})
