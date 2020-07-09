package controller

import (
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"os"
	"os/signal"
	"regexp"
	"syscall"

	"io/ioutil"
	"log"
	"net"
	"net/http"
	"runtime"

	// nolint
	_ "net/http/pprof"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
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

var gpssServer = NewGpssServer()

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

// NewServerController returns a ServerController
// TODO(refactor controller)
func NewServerController(conf *common.Config, intelligencer gpss.IntelligenceService) (*ServerController, error) {
	return &ServerController{
		conf:          conf,
		intelligencer: intelligencer,
		gks:           NewGpkafkaServer(conf, intelligencer),
	}, nil
}

// ServerController is the controller server
// TODO(combine gpkafka server, gpss server to one)
type ServerController struct {
	conf          *common.Config
	intelligencer gpss.IntelligenceService
	gks           *GpkafkaServer
}

func filter(msg string) string {
	return pRegexp.ReplaceAllString(msg, passwordReplacement)
}

func grpcInterceptor(ctx context.Context,
	req interface{},
	info *grpc.UnaryServerInfo,
	handler grpc.UnaryHandler) (resp interface{}, err error) {
	writereq, ok := req.(*api.WriteRequest)

	p, ok1 := peer.FromContext(ctx)
	if !ok1 {
		return nil, errPeerFromGrpcContextFailed
	}

	if ok {
		gplog.Debug("Before: %v, %v, %v, %v", p.Addr, info.FullMethod, writereq.Session, len(writereq.Rows))
	} else {
		msg := fmt.Sprintf("Before: %v, %v, %v,", p.Addr, info.FullMethod, req)
		gplog.Debug(filter(msg))
	}
	func() {
		defer func() {
			if r := recover(); r != nil {
				switch x := r.(type) {
				case string:
					err = errors.New(x)
				case runtime.Error:
					err = errors.Wrap(x, "")
				case error:
					err = x
				default:
					err = errors.New("Unknown panic")
				}
				gplog.Debug("Request error:%v", err)
			}
		}()
		resp, err = handler(ctx, req)
	}()
	if err != nil {
		gplog.Error("RPC method %s failed: %v", info.FullMethod, err)
	}
	//TODO: handler if info.FullMethod is nil
	gplog.Debug("After: %v, %v, %v, %+v", p.Addr, info.FullMethod, resp, err)
	return resp, err
}

func setGpssServerConfig(conf *common.Config) {
	common.GpssConfig = conf
}

// Run should panic if there was error, because there are other callers rely on the panic
func (sc *ServerController) Run() {
	conf := sc.conf
	gpkafkaServer := sc.gks
	setGpssServerConfig(conf) // set common gpss config, for kafka reader condfig ssl, TODO(should be with gpss server)
	if !conf.ReuseTables() {
		gplog.Info("gpss will use random external table name, external table won't get reused")
	}

	gpssServer.config = conf

	s, err := startGpfdistServer(conf)
	gplog.FatalOnError(err, "gpfdist start failed")
	gpkafkaServer.flowManager = s
	gpssServer.flowManager = s

	grpcaddr := conf.GrpcAddress()
	/* create socket */
	lis, err := net.Listen("tcp", grpcaddr)
	if err != nil {
		log.Fatalf("Failed to Listen port %v : %v", grpcaddr, err.Error())
	} else {
		gplog.Info("gpss listening on %s", grpcaddr)
	}

	var ser *grpc.Server
	if conf.GpssUseSSL() {
		gplog.Debug("gpss starts with SSL")
		sslConfig := conf.ListenAddress.Certificate
		if sslConfig.CertFile == "" || sslConfig.KeyFile == "" {
			log.Fatalf("gpss TLS keys are not configured")
		}
		certificate, err := tls.LoadX509KeyPair(sslConfig.CertFile, sslConfig.KeyFile)
		if err != nil {
			log.Fatalf("could not load TLS keys: %v", err.Error())
		}
		certPool := x509.NewCertPool()
		ca, err := ioutil.ReadFile(sslConfig.CAFile)
		if err != nil {
			//TODO: should we report error here
			log.Fatalf("could not read ca file: %v", err.Error())
		}
		if ok := certPool.AppendCertsFromPEM(ca); !ok {
			log.Fatalf("could not append ca")
		}
		creds := credentials.NewTLS(&tls.Config{
			ClientAuth:   tls.NoClientCert,
			Certificates: []tls.Certificate{certificate},
			ClientCAs:    certPool,
		})
		ser = grpc.NewServer(grpc.UnaryInterceptor(grpcInterceptor), grpc.Creds(creds))
	} else {
		/* init grpc server */
		ser = grpc.NewServer(grpc.UnaryInterceptor(grpcInterceptor))
	}
	dataapi.RegisterGpssServer(ser, gpssServer)
	jobapi.RegisterJobServiceServer(ser, gpkafkaServer)
	healthpb.RegisterHealthServer(ser, gpssServer)

	reflection.Register(ser)

	sigChannel := make(chan os.Signal, 1)
	signal.Notify(sigChannel, syscall.SIGUSR1)
	go func() {
		sig := <-sigChannel
		switch sig {
		case syscall.SIGUSR1:
			ser.Stop()
		default:
		}
	}()

	/* sanity check */
	if err := ser.Serve(lis); err != nil {
		log.Fatalf("Failed to serve: %v", err)
	}
}

// StartGpfdistServer starts a gpfdist server
func startGpfdistServer(conf *common.Config) (s *gpfdist.Server, err error) {
	s = gpfdist.NewServer(conf.GpfdistBindAddress())
	if conf.GpfdistUseSSL() {
		sslConfig := &conf.Gpfdist.Certificate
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
	conf := sc.conf
	s, err := startGpfdistServer(conf)
	gpkafkaServer.flowManager = s
	return gpkafkaServer, err
}

// StartDebugServer start a debug server, it will panic if failed
// address is something like "127.0.0.1:8080"
func StartDebugServer(address string) {
	go func() {
		// if cloud not start debug server in debug mode, init should failed, so panic here
		gplog.FatalOnError(http.ListenAndServe(address, nil))
	}()
}

// Shadow shadows the password using key in config
func (sc *ServerController) Shadow(ctx context.Context, password string) (hash string, err error) {
	key := sc.conf.GetShadowKey()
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
