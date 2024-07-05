package dataconfig

import (
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
)

var _ = Describe("data config test", func() {
	Describe("GetDBConfigByConnectRequest test", func() {
		It("get db config by request ", func() {
			host := "localhost"
			port := int32(5000)
			password := "changeme"
			user := "test"
			db := "testdb"
			request := &api.ConnectRequest{
				Host:     host,
				Port:     port,
				Username: user,
				Password: password,
				DB:       db,
			}
			gpConn := GetDBConfigByConnectRequest(request)
			Expect(gpConn.Database).To(Equal(db))
			Expect(gpConn.User).To(Equal(user))
			Expect(gpConn.Password).To(Equal(password))
			Expect(gpConn.Host).To(Equal(host))
			Expect(gpConn.Port).To(Equal(int(port)))
		})
	})
	Describe("get dataconfig input test suite", func() {
		It("Insert operation, errorlimit count only", func() {
			request := &api.OpenRequest{
				Option: &api.OpenRequest_InsertOption{
					InsertOption: &api.InsertOption{
						ErrorLimitCount: int64(1000),
					},
				},
			}
			input, err := getDataConfigInput(request)
			Expect(err).Should(BeNil())
			Expect(input.ErrorLimit.String()).Should(Equal("1000"))
		})
		It("Insert operation, errorlimit percentage only", func() {
			request := &api.OpenRequest{
				Option: &api.OpenRequest_InsertOption{
					InsertOption: &api.InsertOption{
						ErrorLimitPercentage: 20,
					},
				},
			}
			input, err := getDataConfigInput(request)
			Expect(err).Should(BeNil())
			Expect(input.ErrorLimit.String()).Should(Equal("20%"))
		})
		It("Insert operation, errorlimit count and percentage are both configured, use count", func() {
			request := &api.OpenRequest{
				Option: &api.OpenRequest_InsertOption{
					InsertOption: &api.InsertOption{
						ErrorLimitCount:      int64(1000),
						ErrorLimitPercentage: 20,
					},
				},
			}
			input, err := getDataConfigInput(request)
			Expect(err).Should(BeNil())
			Expect(input.ErrorLimit.String()).Should(Equal("1000"))
		})
		It("Insert operation, check insert columns", func() {
			request := &api.OpenRequest{
				Option: &api.OpenRequest_InsertOption{
					InsertOption: &api.InsertOption{
						InsertColumns: []string{"c1", "c2", "c3"},
					},
				},
			}
			input, err := getDataConfigInput(request)
			Expect(err).Should(BeNil())
			Expect(input.Content.GetColumns()).To(Equal([]shared.Column{{Name: "c1", Type: shared.KeywordIgnored},
				{Name: "c2", Type: shared.KeywordIgnored},
				{Name: "c3", Type: shared.KeywordIgnored}}))
		})
		It("Merge operation, check insert columns", func() {
			request := &api.OpenRequest{
				Option: &api.OpenRequest_MergeOption{
					MergeOption: &api.MergeOption{
						InsertColumns: []string{"c1", "c2", "c3"},
					},
				},
			}
			input, err := getDataConfigInput(request)
			Expect(err).Should(BeNil())
			Expect(input.Content.GetColumns()).To(Equal([]shared.Column{{Name: "c1", Type: shared.KeywordIgnored},
				{Name: "c2", Type: shared.KeywordIgnored},
				{Name: "c3", Type: shared.KeywordIgnored}}))
		})
	})
	Describe("get dataconfig output test suite", func() {
		It("Insert operation, check insert mode", func() {
			request := &api.OpenRequest{
				SchemaName: "schema",
				TableName:  "test",
				Option: &api.OpenRequest_InsertOption{
					InsertOption: &api.InsertOption{
						InsertColumns: []string{"c1", "c2", "c3"},
					},
				},
			}
			output, err := getDataConfigOutput(request)
			Expect(err).Should(BeNil())
			Expect(output.Schema).Should(Equal("schema"))
			Expect(output.Table).Should(Equal("test"))
			Expect(output.Mode).Should(Equal(shared.ModeInsert))
		})
		It("Update operation, check update columns", func() {
			match := []string{"m1", "m2"}
			update := []string{"u1", "u2"}
			cond := "m1=1"
			request := &api.OpenRequest{
				Option: &api.OpenRequest_UpdateOption{
					UpdateOption: &api.UpdateOption{
						MatchColumns:  match,
						UpdateColumns: update,
						Condition:     cond,
					},
				},
			}
			output, err := getDataConfigOutput(request)
			Expect(err).Should(BeNil())
			Expect(output.Mode).Should(Equal(shared.ModeUpdate))
			Expect(output.MatchColumns).To(Equal(match))
			Expect(output.UpdateColumns).To(Equal(update))
			Expect(output.UpdateCondition).To(Equal(cond))
		})
		It("Merge operation, check merge columns", func() {
			insert := []string{"c1", "m1", "m2", "u1", "u2"}
			match := []string{"m1", "m2"}
			update := []string{"u1", "u2"}
			cond := "m1=1"
			request := &api.OpenRequest{
				Option: &api.OpenRequest_MergeOption{
					MergeOption: &api.MergeOption{
						InsertColumns: insert,
						MatchColumns:  match,
						UpdateColumns: update,
						Condition:     cond,
					},
				},
			}
			output, err := getDataConfigOutput(request)
			Expect(err).Should(BeNil())
			Expect(output.Mode).Should(Equal(shared.ModeMerge))
			Expect(output.MatchColumns).To(Equal(match))
			Expect(output.UpdateColumns).To(Equal(update))
			Expect(output.UpdateCondition).To(Equal(cond))
		})
	})
	Describe("dataapi format test suite", func() {
		It("format type is csv", func() {
			request := &api.OpenRequest{
				Option: &api.OpenRequest_InsertOption{
					InsertOption: &api.InsertOption{
						InsertColumns: []string{"c1", "c2", "c3"},
					},
				},
				Format: &api.OpenRequest_Csv{
					Csv: &api.FormatCSV{
						Columns:   []*api.IntermediateColumn{{Name: "c1", Type: "int"}},
						Delimiter: ",",
					},
				},
			}
			input, err := getDataConfigInput(request)
			Expect(err).Should(BeNil())
			Expect(input.Content.GetColumns()).To(Equal([]shared.Column{{Name: "c1", Type: "int"}}))
		})
		It("format type is delimited", func() {
			request := &api.OpenRequest{
				Option: &api.OpenRequest_InsertOption{
					InsertOption: &api.InsertOption{
						InsertColumns: []string{"c1", "c2", "c3"},
					},
				},
				Format: &api.OpenRequest_Delimited{
					Delimited: &api.FormatDelimited{
						Columns:   []*api.IntermediateColumn{{Name: "c1", Type: "int"}},
						Delimiter: ",",
					},
				},
			}
			input, err := getDataConfigInput(request)
			Expect(err).Should(BeNil())
			Expect(input.Content.GetColumns()).To(Equal([]shared.Column{{Name: "c1", Type: "int"}}))
		})
		It("format type is Avro with source column name set", func() {
			request := &api.OpenRequest{
				Option: &api.OpenRequest_InsertOption{
					InsertOption: &api.InsertOption{
						InsertColumns: []string{"c1", "c2", "c3"},
					},
				},
				Format: &api.OpenRequest_Avro{
					Avro: &api.FormatAvro{
						SourceColumnName: "c1",
						SchemaUrl:        "http://gpadmin:changeme@localhost:8081",
					},
				},
			}
			input, err := getDataConfigInput(request)
			Expect(err).Should(BeNil())
			Expect(input.Content.GetColumns()).To(Equal([]shared.Column{{Name: "c1", Type: "JSON"}}))
		})
		It("format type is Avro without source column name", func() {
			request := &api.OpenRequest{
				Option: &api.OpenRequest_InsertOption{
					InsertOption: &api.InsertOption{
						InsertColumns: []string{"c1", "c2", "c3"},
					},
				},
				Format: &api.OpenRequest_Avro{
					Avro: &api.FormatAvro{
						SchemaUrl: "http://gpadmin:changeme@localhost:8081",
					},
				},
			}
			input, err := getDataConfigInput(request)
			Expect(err).Should(BeNil())
			Expect(input.Content.GetColumns()).To(Equal([]shared.Column{{Name: "c1", Type: "JSON"}}))
		})
		It("format type is json", func() {
			request := &api.OpenRequest{
				Option: &api.OpenRequest_InsertOption{
					InsertOption: &api.InsertOption{
						InsertColumns: []string{"c1", "c2", "c3"},
					},
				},
				Format: &api.OpenRequest_Json{
					Json: &api.FormatJSON{
						Column: &api.IntermediateColumn{
							Name: "c1",
							Type: "json",
						},
					},
				},
			}
			input, err := getDataConfigInput(request)
			Expect(err).Should(BeNil())
			Expect(input.Content.GetColumns()).To(Equal([]shared.Column{{Name: "c1", Type: "JSON"}}))
		})
		It("format type is binary", func() {
			request := &api.OpenRequest{
				Option: &api.OpenRequest_InsertOption{
					InsertOption: &api.InsertOption{
						InsertColumns: []string{"c1", "c2", "c3"},
					},
				},
				Format: &api.OpenRequest_Binary{
					Binary: &api.FormatBinary{
						SourceColumnName: "c1",
					},
				},
			}
			input, err := getDataConfigInput(request)
			Expect(err).Should(BeNil())
			Expect(input.Content.GetColumns()).To(Equal([]shared.Column{{Name: "c1", Type: "BYTEA"}}))
		})
		It("format type is custom", func() {
			request := &api.OpenRequest{
				Option: &api.OpenRequest_InsertOption{
					InsertOption: &api.InsertOption{
						InsertColumns: []string{"c1", "c2", "c3"},
					},
				},
				Format: &api.OpenRequest_Custom{
					Custom: &api.FormatCustom{
						Columns: []*api.IntermediateColumn{{Name: "c1", Type: "int"}},
						Name:    "customfmt_in",
						Options: []string{"prefix=\"k_msg_\""},
					},
				},
			}
			input, err := getDataConfigInput(request)
			Expect(err).Should(BeNil())
			Expect(input.Content.GetColumns()).To(Equal([]shared.Column{{Name: "c1", Type: "int"}}))
		})
	})
	Describe("Getter test", func() {
		It("getter of Config ", func() {
			metadata := &shared.ConfigMetadata{Schema: "p"}
			greenplumOutput := &shared.ConfigGreenplumOutput{Table: "t"}
			config := &Config{Metadata: *metadata, Output: *greenplumOutput}
			Expect(config.GetAlert()).To(BeNil())
			Expect(config.GetConfigKeyByID(0)).To(Equal(""))
			Expect(config.GetSchedule()).To(BeNil())
			Expect(config.GetMetadata()).To(Equal(metadata))
			Expect(config.GetGreenplumOutput()).To(Equal(greenplumOutput))
			Expect(func() { config.GetGreenplumInputs() }).Should(PanicWith("unsupported by foreign source job"))
		})
	})
})
