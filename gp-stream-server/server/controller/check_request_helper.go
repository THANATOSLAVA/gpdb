package controller

import (
	"fmt"

	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
)

// CheckRequestHelper is a wrapper for helper methods to check dataapi rpc requests.
// This can be mocked in unit tests.
type CheckRequestHelper interface {
	CheckOpenRequest(*api.OpenRequest) error
	CheckWriteRequest(*api.WriteRequest) error
	CheckCloseRequest(*api.CloseRequest) error
	CheckListTableRequest(*api.ListTableRequest) error
	CheckListSchemaRequest(*api.ListSchemaRequest) error
	CheckDescribeTableRequest(*api.DescribeTableRequest) error
}

// NewCheckRequestHelper creates a CheckRequestHelper instance.
func NewCheckRequestHelper() CheckRequestHelper {
	return &CheckRequestHelperImpl{}
}

// CheckRequestHelperImpl implements CheckRequestHelper interface.
type CheckRequestHelperImpl struct {
}

// CheckOpenRequest whether OpenRequest is valid.
func (h *CheckRequestHelperImpl) CheckOpenRequest(request *api.OpenRequest) error {
	if request.Session == nil {
		return fmt.Errorf("Missing Session")
	}

	if request.Option == nil {
		return fmt.Errorf("Option not provided")
	}

	switch option := request.Option.(type) {
	case *api.OpenRequest_InsertOption:
		if len(option.InsertOption.InsertColumns) == 0 {
			return fmt.Errorf("InsertColumns not provided")
		}
	case *api.OpenRequest_UpdateOption:
		if len(option.UpdateOption.MatchColumns) == 0 {
			return fmt.Errorf("MatchColumns not provided")
		}
		if len(option.UpdateOption.UpdateColumns) == 0 {
			return fmt.Errorf("UpdateColumns not provided")
		}
	case *api.OpenRequest_MergeOption:
		if len(option.MergeOption.InsertColumns) == 0 {
			return fmt.Errorf("merge InsertColumns not provided")
		}
		if len(option.MergeOption.MatchColumns) == 0 {
			return fmt.Errorf("merge MatchColumns not provided")
		}
		if len(option.MergeOption.UpdateColumns) == 0 {
			return fmt.Errorf("merge UpdateColumns not provided")
		}
	default:
		return fmt.Errorf("Unknown operation")
	}
	return nil
}

// CheckWriteRequest whether WriteRequest is valid.
func (h *CheckRequestHelperImpl) CheckWriteRequest(request *api.WriteRequest) error {
	if request.Session == nil {
		return fmt.Errorf("Missing Session")
	}

	if request.Rows == nil {
		return fmt.Errorf("Missing Rows")
	}
	return nil
}

// CheckCloseRequest whether CloseRequest is valid.
func (h *CheckRequestHelperImpl) CheckCloseRequest(request *api.CloseRequest) error {
	if request.Session == nil {
		return fmt.Errorf("Missing Session")
	}
	return nil
}

// CheckListTableRequest whether ListTableRequest is valid.
func (h *CheckRequestHelperImpl) CheckListTableRequest(request *api.ListTableRequest) error {
	if request.Session == nil {
		return fmt.Errorf("Missing Session")
	}

	if request.Schema == "" {
		return fmt.Errorf("Missing Schema")
	}
	return nil
}

// CheckListSchemaRequest whether ListSchemaRequest is valid.
func (h *CheckRequestHelperImpl) CheckListSchemaRequest(request *api.ListSchemaRequest) error {
	if request.Session == nil {
		return fmt.Errorf("Missing Session")
	}
	return nil
}

// CheckDescribeTableRequest whether DescribeTableRequest is valid.
func (h *CheckRequestHelperImpl) CheckDescribeTableRequest(request *api.DescribeTableRequest) error {
	if request.Session == nil {
		return fmt.Errorf("Missing Session")
	}
	if request.SchemaName == "" {
		return fmt.Errorf("Missing SchemaName")
	}
	if request.TableName == "" {
		return fmt.Errorf("Missing TableName")
	}
	return nil
}
