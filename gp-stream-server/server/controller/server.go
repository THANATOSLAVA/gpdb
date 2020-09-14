package controller

import (
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"os"
	"regexp"
	"runtime"
	"runtime/debug"

	"io/ioutil"
	"net"
	"net/http"

	// nolint
	_ "net/http/pprof"

	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/common"
	"github.com/pivotal/gp-stream-server/parse"
	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
	dataapi "github.com/pivotal/gp-stream-server/server/api/proto/go"
	jobapi "github.com/pivotal/gp-stream-server/server/api/proto/go/job"
	"github.com/pivotal/gp-stream-server/utils/gpfdist"
	"github.com/pivotal/gp-stream-server/utils/util"
	"github.com/pkg/errors"
	"golang.org/x/net/context"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/reflection"
)

const (
	// keyword is `password` (case insensitive)
	// delimiter is `:`
	// the password value field must be quoted by ""
	passwordPattern     = `(?i)"?(password)"? *: *"[^"]*"`
	passwordReplacement = `${1}: "*"`
)

var (
	pRegexp                      = regexp.MustCompile(passwordPattern)
	errPeerFromGrpcContextFailed = errors.New("peer from grpc context failed")
)

// Options contains extra options to create or run server controller
type Options struct {
	Conf          *common.Config
	Intelligencer gpss.IntelligenceService
	Collector     gpss.JobCollectService
	JobStore      gpss.JobStoreService

	ClearJobStore bool
}

// NewServerController returns a ServerController
// TODO(refactor controller)
func NewServerController(opts *Options) (*ServerController, error) {
	// opts should never be nil
	gks := NewGpkafkaServer(opts.Conf, opts.Intelligencer, opts.Collector, opts.JobStore)
	sc := &ServerController{
		options: opts,
		gks:     gks,
	}

	return sc, nil
}

// ServerController is the controller server
// TODO(combine gpkafka server, gpss server to one)
type ServerController struct {
	options *Options
	gks     *GpkafkaServer

	// grpc server stuff
	grpcServer *grpc.Server
	lis        net.Listener
}

func filter(msg string) string {
	return pRegexp.ReplaceAllString(msg, passwordReplacement)
}

func grpcInterceptor(ctx context.Context,
	req interface{},
	info *grpc.UnaryServerInfo,
	handler grpc.UnaryHandler) (resp interface{}, err error) {
	p, ok := peer.FromContext(ctx)
	if !ok {
		return nil, errPeerFromGrpcContextFailed
	}
	if writereq, ok := req.(*api.WriteRequest); ok {
		gpss.Glogger.Infof("Before: %v, %v, %v, %v", p.Addr, info.FullMethod, writereq.Session, len(writereq.Rows))
	} else {
		msg := fmt.Sprintf("Before: %v, %v, %v,", p.Addr, info.FullMethod, req)
		gpss.Glogger.Info(filter(msg))
	}

	defer func() {
		if r := recover(); r != nil {
			switch x := r.(type) {
			case string:
				err = errors.New(x)
			case runtime.Error:
				err = errors.Wrap(x, "runtime error")
			case error:
				err = x
			default:
				err = fmt.Errorf("unknown panic: %v", r)
			}
			gpss.Glogger.Errorf("Request error:%v, stacktrace: %s", err, debug.Stack())
		}
	}()

	resp, err = handler(ctx, req)
	if err != nil {
		gpss.Glogger.Errorf("RPC method %s failed: %v", info.FullMethod, err)
	}
	gpss.Glogger.Infof("After: %v, %v, %v, %+v", p.Addr, info.FullMethod, resp, err)
	return resp, err
}

const randomExternalMsg = "gpss will use random external table name, external table won't be get reused"

// Prepare should panic if there was error, because there are other callers rely on the panic
func (sc *ServerController) Prepare() {
	ctx := context.Background()
	conf := sc.options.Conf
	gpkafkaServer := sc.gks

	sc.clearJobStore(ctx)

	if !conf.ReuseTables() {
		gpss.Glogger.Info(randomExternalMsg)
	}
	s, err := sc.startGpfdistServer()
	if nil != err {
		gpss.Glogger.Fatalf("gpfdist start failed: %v", err)
	}
	gpssServer := NewGpssServer(s, conf)
	gpkafkaServer.flowManager = s
	gpkafkaServer.resume(ctx)
	grpcaddr := conf.GrpcAddress()
	/* create socket */
	sc.lis, err = net.Listen("tcp", grpcaddr)
	if err != nil {
		gpss.Glogger.Fatalf("Failed to Listen port %v : %v", grpcaddr, err)
	} else {
		gpss.Glogger.Infof("gpss listening on %s", grpcaddr)
	}

	if conf.GpssUseSSL() {
		gpss.Glogger.Debug("gpss starts with SSL")
		sslConfig := conf.ListenAddress.Certificate
		if sslConfig.CertFile == "" || sslConfig.KeyFile == "" {
			gpss.Glogger.Fatalf("gpss TLS keys are not configured")
		}
		certificate, err := tls.LoadX509KeyPair(sslConfig.CertFile, sslConfig.KeyFile)
		if err != nil {
			gpss.Glogger.Fatalf("could not load TLS keys: %v", err.Error())
		}
		certPool := x509.NewCertPool()
		ca, err := ioutil.ReadFile(sslConfig.CAFile)
		if err != nil {
			//TODO: should we report error here
			gpss.Glogger.Fatalf("could not read ca file: %v", err.Error())
		}
		if ok := certPool.AppendCertsFromPEM(ca); !ok {
			gpss.Glogger.Fatalf("could not append ca")
		}
		creds := credentials.NewTLS(&tls.Config{
			ClientAuth:   tls.NoClientCert,
			Certificates: []tls.Certificate{certificate},
			ClientCAs:    certPool,
		})
		sc.grpcServer = grpc.NewServer(grpc.UnaryInterceptor(grpcInterceptor), grpc.Creds(creds))
	} else {
		/* init grpc server */
		sc.grpcServer = grpc.NewServer(grpc.UnaryInterceptor(grpcInterceptor))
	}
	dataapi.RegisterGpssServer(sc.grpcServer, gpssServer)
	jobapi.RegisterJobServiceServer(sc.grpcServer, gpkafkaServer)
	healthpb.RegisterHealthServer(sc.grpcServer, gpssServer)
	reflection.Register(sc.grpcServer)
}

// Serve the grpc request
func (sc *ServerController) Serve() {
	if err := sc.grpcServer.Serve(sc.lis); err != nil {
		gpss.Glogger.Fatalf("Failed to serve: %v", err)
	}
}

// Stop the server gracefully
func (sc *ServerController) Stop() {
	sc.grpcServer.Stop()
}

// StartGpfdistServer starts a gpfdist server
func (sc *ServerController) startGpfdistServer() (s *gpfdist.Server, err error) {
	s = gpfdist.NewServer(sc.options.Conf.GpfdistBindAddress())
	if sc.options.Conf.GpfdistUseSSL() {
		sslConfig := &sc.options.Conf.Gpfdist.Certificate
		s.SetSSL(sslConfig.CertFile, sslConfig.KeyFile, sslConfig.CAFile)
		err = s.StartTLS()
	} else {
		err = s.Start()
	}
	return
}

// GetGpkafkaServerWithGpfdistRunning only return the GpkafkaServer struct and start the gpfdist server inside it
// and do not provide RPC API.
func (sc *ServerController) GetGpkafkaServerWithGpfdistRunning() (*GpkafkaServer, error) {
	gpkafkaServer := sc.gks
	s, err := sc.startGpfdistServer()
	gpkafkaServer.flowManager = s
	return gpkafkaServer, err
}

// StartDebugServer start a debug server, it will panic if failed
// address is something like "127.0.0.1:8080"
func StartDebugServer(address string) {
	go func() {
		// if cloud not start debug server in debug mode, init should failed, so panic here
		gpss.Glogger.Fatal(http.ListenAndServe(address, nil))
	}()
}

// Shadow shadows the password using key in config
func (sc *ServerController) Shadow(ctx context.Context, password string) (hash string, err error) {
	key := sc.options.Conf.GetShadowKey()
	kt := gpss.NewKeyText(key, password)
	hash, err = sc.gks.shadow(ctx, kt)
	return
}

// singleConvert converts a file to new style config.
// if outputName is set, then the content will be written to that file.
func (sc *ServerController) singleConvert(ctx context.Context, filename string, outputName string) (err error) {
	defer func() { err = util.ErrWrap(err, "singleConvert failed") }()
	f, err := os.OpenFile(filename, os.O_RDWR, 0644)
	if nil != err {
		return
	}

	defer f.Close()
	content, err := ioutil.ReadAll(f)
	if nil != err {
		return
	}
	replacement, err := parse.ConfigConvert(content)

	if nil != err {
		return
	}
	if "" == outputName || filename == outputName {
		err = f.Truncate(0)
		if nil != err {
			return
		}
		_, err = f.Seek(0, 0)
		if nil != err {
			return
		}
		_, err = f.Write(replacement)
		return
	}
	// write to file outputName
	out, err := os.OpenFile(outputName, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0644)
	if nil != err {
		return
	}
	defer out.Close()
	_, err = out.Write(replacement)
	return
}

// BatchConvert converts files matched by the pattern expression.
func (sc *ServerController) BatchConvert(ctx context.Context, files []string) (list []string, err error) {
	defer func() { err = util.ErrWrap(err, "BatchConvert failed") }()
	for _, file := range files {
		err = sc.singleConvert(ctx, file, "")
		if nil != err {
			return
		}
		list = append(list, file)
	}
	return
}

func (sc *ServerController) clearJobStore(ctx context.Context) {
	gpkafkaServer := sc.gks
	// Clear job store if necessary
	if sc.options.ClearJobStore {
		result, err := gpkafkaServer.jobStore.Remove(ctx, &gpss.JobStoreRemoveRequest{All: true})
		if err == nil {
			gpss.Glogger.Infof("%d jobs were removed from store. Failed to remove %d jobs.",
				len(result.RemovedIDs), len(result.FailedIDs))
		}
	}
}
