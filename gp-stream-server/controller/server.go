package controller

import (
	"bytes"
	"fmt"
	"log"
	"net"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"golang.org/x/net/context"

	google_protobuf2 "github.com/golang/protobuf/ptypes/empty"
	"github.com/greenplum-db/gpss/api"
	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

type server struct{}

// S is a grpc server structure.
var S = &server{}

// Run
func Run(grpcaddr string) {
	/* create socket */
	lis, err := net.Listen("tcp", grpcaddr)
	if err != nil {
		log.Fatalf("Failed to Listen port %v : %v", grpcaddr, err.Error())
	}

	/* init grpc server */
	ser := grpc.NewServer()
	api.RegisterGpssServer(ser, S)

	reflection.Register(ser)

	/* sanity check */
	if err := ser.Serve(lis); err != nil {
		log.Fatalf("Failed to serve: %v", err)
	}
}

func buildConnString(in *api.OpenRequest) string {
	var opts bytes.Buffer

	if len(in.GetHost()) > 0 {
		opts.WriteString(fmt.Sprintf("host=%s ", in.GetHost()))
	}

	if in.GetPort() > 0 {
		opts.WriteString(fmt.Sprintf("port=%v ", in.GetPort()))
	}

	if len(in.GetUsername()) > 0 {
		opts.WriteString(fmt.Sprintf("user=%s ", in.GetUsername()))
	}

	if len(in.GetPassword()) > 0 {
		opts.WriteString(fmt.Sprintf("password=%s ", in.GetPassword()))
	}

	if len(in.GetDB()) > 0 {
		opts.WriteString(fmt.Sprintf("dbname=%s ", in.GetDB()))
	}

	if in.GetUseSSL() {
		opts.WriteString(fmt.Sprintf("sslmode=verify-full"))
	} else {
		opts.WriteString(fmt.Sprintf("sslmode=disable"))
	}

	return opts.String()
}

// Open establishes a connection to GreenplumDB cluster,
// and returns Session object.
func (s *server) Open(ctx context.Context, request *api.OpenRequest) (*api.Session, error) {
	opt := buildConnString(request)
	sessid, err := GetSessionManager().NewSession(opt)
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	return &api.Session{ID: sessid}, nil
}

// Close frees all resources allocated for a session.
func (s *server) Close(ctx context.Context, session *api.Session) (*google_protobuf2.Empty, error) {
	err := GetSessionManager().DelSession(session.ID)
	if err != nil {
		err = status.Error(codes.Internal, err.Error())
	}
	return &google_protobuf2.Empty{}, err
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
func (s *server) ListSchema(ctx context.Context, session *api.ListSchemaRequest) (*api.Schemas, error) {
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
