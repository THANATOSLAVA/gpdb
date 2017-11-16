package controller

import (
	"log"
	"net"

	"golang.org/x/net/context"

	google_protobuf2 "github.com/golang/protobuf/ptypes/empty"
	"github.com/greenplum-db/gpss/api"
	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

type server struct{}

// Run
func Run(grpcaddr string) {
	/* create socket */
	lis, err := net.Listen("tcp", grpcaddr)
	if err != nil {
		log.Fatalf("Failed to Listen port %v : %v", grpcaddr, err.Error())
	}

	/* init grpc server */
	ser := grpc.NewServer()
	api.RegisterGpssServer(ser, &server{})

	reflection.Register(ser)

	/* sanity check */
	if err := ser.Serve(lis); err != nil {
		log.Fatalf("Failed to serve: %v", err)
	}
}

// Open establishes a connection to GreenplumDB cluster,
// and returns Session object.
func (s *server) Open(ctx context.Context, request *api.OpenRequest) (*api.Session, error) {
	return nil, nil
}

// Close frees all resources allocated for a session.
func (s *server) Close(ctx context.Context, session *api.Session) (*google_protobuf2.Empty, error) {
	return nil, nil
}

// Prepare prepares Session for read or write operation.
func (s *server) Prepare(ctx context.Context, request *api.PrepareRequest) (*google_protobuf2.Empty, error) {
	return nil, nil
}

// Write writes a trunk of data to Session
func (s *server) Write(server api.Gpss_WriteServer) error {
	return nil
}

// ListSchema lists all available schemas in a database
func (s *server) ListSchema(ctx context.Context, session *api.Session) (*api.Schemas, error) {
	return nil, nil
}

// ListTable lists all tables and views in a schema
func (s *server) ListTable(ctx context.Context, request *api.ListTableRequest) (*api.ListTableResponse, error) {
	return nil, nil
}

// DescribeTable decribes table metadata(column name and column type)
func (s *server) DescribeTable(ctx context.Context, request *api.DescribeTableRequest) (*api.DescribeTableResponse, error) {
	return nil, nil
}
