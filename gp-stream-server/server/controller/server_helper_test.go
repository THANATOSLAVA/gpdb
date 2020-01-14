package controller

import (
	"fmt"
	"strings"

	gomock "github.com/golang/mock/gomock"
	"github.com/pivotal/gp-stream-server/common"
	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
	"github.com/pivotal/gp-stream-server/utils/db"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
)

var _ = Describe("", func() {
	var (
		mockConn       *db.MockGPDBConnection
		mockColumnType *db.MockColumnType
		testGpssServer *GpssServer
		helper         *ServerHelperImpl
		ctrl           *gomock.Controller
	)

	BeforeEach(func() {
		ctrl = gomock.NewController(T)
		mockConn = db.NewMockGPDBConnection(ctrl)
		mockColumnType = db.NewMockColumnType(ctrl)
		testGpssServer = &GpssServer{
			config: &common.Config{
				Gpfdist: common.GpfdistConfig{
					ReuseTables: true,
				},
			},
		}
		helper = &ServerHelperImpl{}
	})
	AfterEach(func() {
		ctrl.Finish()
	})

	Describe("tableContainsColumns test suite", func() {
		It("Get table columns fail", func() {
			mockConn.EXPECT().DescribeTable(gomock.Any(), gomock.Any()).Return(nil, fmt.Errorf("error"))
			request := &api.OpenRequest{
				TableName: "table",
			}
			err := helper.TableContainsColumns(request.SchemaName, request.TableName, []string{}, mockConn)
			Expect(err).Should(Equal(fmt.Errorf("error")))
		})

		It("table contains all the testing columns", func() {
			col1 := db.ColumnAttribute{ColumnName: "col1"}
			col2 := db.ColumnAttribute{ColumnName: "col2"}
			col3 := db.ColumnAttribute{ColumnName: "col3"}
			cols := []db.ColumnType{&col1, &col2, &col3}

			mockConn.EXPECT().DescribeTable(gomock.Any(), gomock.Any()).Return(cols, nil)
			columns := []string{"col1", "col3", "col2", "col3", "col1"}
			err := helper.TableContainsColumns("", "", columns, mockConn)
			Expect(err).To(BeNil())
		})

		It("table doesn't contain one of the testing columns", func() {
			col1 := db.ColumnAttribute{ColumnName: "col1"}
			cols := []db.ColumnType{&col1}

			mockConn.EXPECT().DescribeTable(gomock.Any(), gomock.Any()).Return(cols, nil)
			columns := []string{"col5", "col1"}
			helper := ServerHelperImpl{}
			err := helper.TableContainsColumns("", "", columns, mockConn)
			Expect(err).Should(Equal(fmt.Errorf("Missing column col5")))
		})
	})

	Describe("PrepareExtTable test suite", func() {
		It("returns error when failed to check source table exist", func() {
			errMsg := "failed to check table"
			mockConn.EXPECT().CheckTableExist(gomock.Any(), gomock.Any()).Return(false, fmt.Errorf(errMsg))

			request := &api.OpenRequest{
				Session:    &api.Session{ID: "sessionid"},
				SchemaName: "a",
				TableName:  "b",
				Option: &api.OpenRequest_InsertOption{
					InsertOption: &api.InsertOption{
						InsertColumns: []string{"a"},
					},
				},
			}

			_, err := helper.PrepareExtTable(testGpssServer, request, mockConn)
			Expect(err.Error()).Should(Equal(errMsg))
		})

		It("returns error when the source table does not exist", func() {
			mockConn.EXPECT().CheckTableExist(gomock.Any(), gomock.Any()).Return(false, nil)

			errMsg := "Table not found"
			request := &api.OpenRequest{
				Session:    &api.Session{ID: "sessionid"},
				SchemaName: "a",
				TableName:  "b",
				Option: &api.OpenRequest_InsertOption{
					InsertOption: &api.InsertOption{
						InsertColumns: []string{"a"},
					},
				},
			}
			_, err := helper.PrepareExtTable(testGpssServer, request, mockConn)
			Expect(strings.Contains(err.Error(), errMsg)).Should(BeTrue())
		})

		It("returns error when the source table dose not contain the specified columns", func() {
			mockConn.EXPECT().CheckTableExist(gomock.Any(), gomock.Any()).Return(true, nil)

			columnName := "col1"
			errMsg := "Missing column"

			mockColumnType.EXPECT().Name().Return("aaaaa")
			mockConn.EXPECT().DescribeTable(gomock.Any(), gomock.Any()).Return(
				[]db.ColumnType{
					mockColumnType,
				}, nil)

			request := &api.OpenRequest{
				Session:    &api.Session{ID: "sessionid"},
				SchemaName: "a",
				TableName:  "b",
				Option: &api.OpenRequest_InsertOption{
					InsertOption: &api.InsertOption{
						InsertColumns: []string{columnName},
					},
				},
			}

			_, err := helper.PrepareExtTable(testGpssServer, request, mockConn)
			Expect(strings.Contains(err.Error(), errMsg)).Should(BeTrue())
		})
	})
})
