package controller

import (
	"reflect"
	"testing"

	"github.com/greenplum-db/gpss/api"
	"golang.org/x/net/context"
)

func Test_server_Open(t *testing.T) {
	type args struct {
		ctx     context.Context
		request *api.OpenRequest
	}
	tests := []struct {
		name    string
		s       *server
		args    args
		want    *api.Session
		wantErr bool
	}{
	// TODO: Add test cases.
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := &server{}
			got, err := s.Open(tt.args.ctx, tt.args.request)
			if (err != nil) != tt.wantErr {
				t.Errorf("server.Open() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("server.Open() = %v, want %v", got, tt.want)
			}
		})
	}
}
