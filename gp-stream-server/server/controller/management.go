package controller

import (
	"context"

	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
	"github.com/pivotal/gp-stream-server/version"
)

// Management is the manage info of gpss binary.
type Management struct {
	version string
}

func newManagement() (*Management, error) {
	return &Management{
		version: version.Version,
	}, nil
}

// Version returns the gpss server binary version info.
func (m *Management) Version(ctx context.Context, req *api.VersionRequest) (resp *api.VersionResponse, err error) {
	resp = &api.VersionResponse{
		Version: m.version,
	}
	return
}
