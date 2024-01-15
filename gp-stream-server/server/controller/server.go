package controller

import (
	"fmt"
	"os"
	"runtime"
	"runtime/debug"
	"time"

	"github.com/pivotal/gp-stream-server/cluster"

	"io/ioutil"
	"net"
	"net/http"

	// nolint
	_ "net/http/pprof"

	"context"

	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/common"
	"github.com/pivotal/gp-stream-server/event"
	"github.com/pivotal/gp-stream-server/listener"
	"github.com/pivotal/gp-stream-server/manager"
	"github.com/pivotal/gp-stream-server/parse"
	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
	dataapi "github.com/pivotal/gp-stream-server/server/api/proto/go"
	"github.com/pivotal/gp-stream-server/utils/gpfdist"
	"github.com/pivotal/gp-stream-server/utils/util"
	"github.com/pkg/errors"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/reflection"
)

var (
	errPeerFromGrpcContextFailed = errors.New("peer from grpc context failed")
	errServerIsShuttingDown      = errors.New("server is shutting down and can't accept requests")
	serverConf                   *common.Config
	enableAuth                   = false
	intelligencer                gpss.IntelligenceService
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
func NewServerController(opts *Options) (sc *ServerController, err error) {
	// opts should never be nil
	collectorListener, err := listener.NewJobCollectorListener(opts.Collector)
	if err != nil {
		return
	}
	jobStoreListener, err := listener.NewJobStoreListener(opts.JobStore)
	if err != nil {
		return
	}
	notifier, err := listener.NewNotifier()
	if err != nil {
		return
	}
	scheduleListener, err := listener.NewJobScheduleListener()
	if err != nil {
		return
	}

	// difference between local manager and cluster manager:
	// 1. when submit a job, local: save it in local memory; cluster: save it in etcd
	// 2. when start a job, local: run it locally; cluster: update job status to pending, so it can be scheduled later
	// in short, localJobManager is used to manage jobs on local instance,
	// clusterJobManager is used to manage jobs among whole cluster.
	var (
		localJobManager   manager.ManageInterface
		clusterJobManager manager.ManageInterface
		// jm is the job manager to process grpc requests from gpsscli,
		// if gpss is not running with cluster mode, we use localJobManager to process grpc requests,
		// if gpss is running with cluster mode, we use clusterJobManager to process grpc requests.
		jm                      manager.ManageInterface
		clusterManagementServer api.ClusterManagementServer = cluster.NewDummyManagementServer()
	)

	if localJobManager, err = manager.NewManager(manager.WithNotifier(notifier)); err != nil {
		return nil, err
	} else {
		localJobManager.(*manager.Manager).ManagerPrepare()
	}

	if opts.Conf == nil || opts.Conf.Cluster == nil {
		jm = localJobManager
	} else {
		var (
			// worker to serve cluster internal grpc requests
			worker        = cluster.NewWorker(localJobManager, opts.Conf, opts.Intelligencer)
			clusterConfig = opts.Conf.Cluster
			instance      *cluster.Instance
		)
		if instance, err = cluster.NewInstance(opts.Conf, worker); err != nil {
			return nil, err
		}
		clusterJobManager = cluster.NewManager(instance.Etcd, instance.Path)
		if err = worker.Serve(instance, clusterConfig.GetPort()); err != nil {
			gpss.Glogger.Errorf("error start cluster internal grpc server, err:%v", err)
			return nil, err
		}
		jm = clusterJobManager

		clusterManagementServer = cluster.NewManagementServer(instance.Etcd, instance.Path, instance.Coordinator)
	}

	jsOptions := &JobServerOptions{
		ServerConfig: opts.Conf,
		Ins:          opts.Intelligencer,
		JobStore:     opts.JobStore,
		JobManager:   jm,
		Notifier:     notifier,
	}
	js, err := NewJobServer(jsOptions)
	if err != nil {
		return
	}

	sc = &ServerController{
		options:                 opts,
		js:                      js,
		collectorListener:       collectorListener,
		jobStoreListener:        jobStoreListener,
		scheduleListener:        scheduleListener,
		manageServer:            newManagement(),
		clusterManagementServer: clusterManagementServer,
	}
	return
}

// ServerController is the controller server
// TODO(combine gpkafka server, gpss server to one)
type ServerController struct {
	options *Options
	js      *JobServer
	// grpc server stuff
	grpcServer              *grpc.Server
	lis                     net.Listener
	manageServer            *Management
	clusterManagementServer api.ClusterManagementServer

	// listeners
	collectorListener *listener.JobCollectorListener // used to collect job info
	jobStoreListener  *listener.JobStoreListener     // used to update job store
	scheduleListener  *listener.JobScheduleListener
}

func grpcInterceptor(ctx context.Context,
	req interface{},
	info *grpc.UnaryServerInfo,
	handler grpc.UnaryHandler) (resp interface{}, err error) {
	if gpss.IsShuttingDown() {
		return nil, errServerIsShuttingDown
	}
	p, ok := peer.FromContext(ctx)
	if !ok {
		return nil, errPeerFromGrpcContextFailed
	}
	// grpc authentication check
	if enableAuth {
		err := ExecuteCredentialCheck(serverConf, ctx, intelligencer)
		if err != nil {
			return nil, err
		}
	}

	var msg string
	if wr, ok := req.(*api.WriteRequest); ok {
		msg = fmt.Sprintf("Before: %v, %v, %v, %v", p.Addr, info.FullMethod, wr.Session, len(wr.Rows))
	} else {
		msg = fmt.Sprintf("Before: %v, %v", p.Addr, info.FullMethod)
	}
	gpss.Glogger.Debug(msg)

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
			gpss.Glogger.Debugf("Request error:%v, stacktrace: %s", err, debug.Stack())
		}
	}()

	resp, err = handler(ctx, req)
	if err != nil {
		gpss.Glogger.Errorf("RPC method %s failed: %v", info.FullMethod, err)
	}
	gpss.Glogger.Debugf("After: %v, %v, %v, %+v", p.Addr, info.FullMethod, resp, err)
	return resp, err
}

const randomExternalMsg = "gpss will use random external table name, external table won't be get reused"

// Prepare should panic if there was error, because there are other callers rely on the panic
func (sc *ServerController) Prepare() {
	ctx := context.Background()
	conf := sc.options.Conf
	jobServer := sc.js
	serverConf = conf
	if conf.Auth != nil {
		enableAuth = true
	}
	intelligencer = sc.js.intelligencer
	sc.clearJobStore(ctx)

	if !conf.ReuseTables() {
		gpss.Glogger.Info(randomExternalMsg)
	}
	s, err := sc.startGpfdistServer()
	if nil != err {
		gpss.Glogger.Fatalf("gpfdist start failed: %v", err)
	}
	gpfdist.SetInstance(s)
	gpssServer := NewGpssServer(s, conf)
	jobServer.gpfdistServer = s
	jobServer.resume(ctx)
	grpcaddr := conf.GrpcAddress()
	/* create socket */
	sc.lis, err = net.Listen("tcp", grpcaddr)
	if err != nil {
		gpss.Glogger.Fatalf("Failed to Listen port %v : %v", grpcaddr, err)
	} else {
		gpss.Glogger.Infof("gpss listening on %s", grpcaddr)
	}

	kasp, kaep := conf.PrepareKeepaliveArgs()

	if conf.GpssUseSSL() {
		gpss.Glogger.Debug("gpss starts with SSL")
		sslConfig := conf.ListenAddress.Certificate
		// It's guaranteed in GpssUseSSL that CertFile and KeyFile are configured
		creds := credentials.NewTLS(sslConfig.GetTLSConfig())
		if conf.GRPCMaxRecvMsgSize != 0 {
			sc.grpcServer = grpc.NewServer(grpc.MaxRecvMsgSize(conf.GRPCMaxRecvMsgSize), grpc.UnaryInterceptor(grpcInterceptor), grpc.Creds(creds),
				grpc.KeepaliveEnforcementPolicy(kaep), grpc.KeepaliveParams(kasp))
		} else {
			sc.grpcServer = grpc.NewServer(grpc.UnaryInterceptor(grpcInterceptor), grpc.Creds(creds),
				grpc.KeepaliveEnforcementPolicy(kaep), grpc.KeepaliveParams(kasp))
		}

	} else {
		/* init grpc server */
		if conf.GRPCMaxRecvMsgSize != 0 {
			sc.grpcServer = grpc.NewServer(grpc.MaxRecvMsgSize(conf.GRPCMaxRecvMsgSize), grpc.UnaryInterceptor(grpcInterceptor),
				grpc.KeepaliveEnforcementPolicy(kaep), grpc.KeepaliveParams(kasp))
		} else {
			// default max grpc receive message size is 128M
			sc.grpcServer = grpc.NewServer(grpc.MaxRecvMsgSize(128000000), grpc.UnaryInterceptor(grpcInterceptor),
				grpc.KeepaliveEnforcementPolicy(kaep), grpc.KeepaliveParams(kasp))
		}

	}
	dataapi.RegisterGpssServer(sc.grpcServer, gpssServer)
	api.RegisterJobServiceServer(sc.grpcServer, jobServer)
	api.RegisterPublicServer(sc.grpcServer, jobServer)
	healthpb.RegisterHealthServer(sc.grpcServer, gpssServer)
	api.RegisterManagementServiceServer(sc.grpcServer, sc.manageServer)
	api.RegisterClusterManagementServer(sc.grpcServer, sc.clusterManagementServer)
	reflection.Register(sc.grpcServer)

	// register event listeners
	if err = event.RegisterStatusListener(sc.collectorListener); nil != err {
		gpss.Glogger.Fatalf("register collector listener failed: %v", err)
	}
	if err = event.RegisterStatusListener(sc.jobStoreListener); nil != err {
		gpss.Glogger.Fatalf("register job store listener failed: %v", err)
	}
	if err = event.RegisterStatusListener(sc.js.notifier); nil != err {
		gpss.Glogger.Fatalf("register job notifier listener failed: %v", err)
	}
	if err = event.RegisterStatusListener(sc.scheduleListener); nil != err {
		gpss.Glogger.Fatalf("register retry collector listener failed: %v", err)
	}
	sc.scheduleListener.Prepare()
}

// Serve the grpc request
func (sc *ServerController) Serve() {
	gpss.AddShutdownHook(func() {
		gpss.Glogger.Infof("shutting down grpc server")
		gracefulFinished := make(chan struct{})
		go func() {
			defer close(gracefulFinished)
			sc.grpcServer.GracefulStop()
		}()
		// try to graceful stop grpc server, but only wait at most 10 seconds
		select {
		case <-gracefulFinished:
			gpss.Glogger.Infof("grpc server graceful stopped")
		case <-time.After(10 * time.Second):
			sc.grpcServer.Stop()
			gpss.Glogger.Infof("grpc server stopped")
		}
	})
	if err := sc.grpcServer.Serve(sc.lis); err != nil {
		gpss.Glogger.Fatalf("Failed to serve: %v", err)
	}
}

// Stop the server gracefully
func (sc *ServerController) Stop() {
	sc.grpcServer.Stop()
}

// StartGpfdistServer starts a gpfdist server
func (sc *ServerController) startGpfdistServer() (s gpfdist.Server, err error) {
	s = gpfdist.NewServer(sc.options.Conf.GpfdistBindAddress())
	if sc.options.Conf.GpfdistUseSSL() {
		sslConfig := sc.options.Conf.Gpfdist.Certificate
		err = s.Start(sslConfig.GetTLSConfig())
	} else {
		err = s.Start(nil)
	}
	return
}

// GetGpkafkaServerWithGpfdistRunning only return the JobServer struct and start the gpfdist server inside it
// and do not provide RPC API.
func (sc *ServerController) GetGpkafkaServerWithGpfdistRunning() (*JobServer, error) {
	jobServer := sc.js
	s, err := sc.startGpfdistServer()
	jobServer.gpfdistServer = s
	return jobServer, err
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
	hash, err = sc.js.shadow(ctx, kt)
	return
}

// ConvertYamlToV3 converts a file to new style config.
// if editInPlace is true, then the origin file content will be replaced and the replacement will be empty.
// else, the replacement will be returned.
func (sc *ServerController) ConvertYamlToV3(ctx context.Context, filename string, editInPlace bool) (replacement []byte, err error) {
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
	replacement, err = parse.ConfigConvert(content)
	if !editInPlace || nil != err {
		return
	}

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

func (sc *ServerController) clearJobStore(ctx context.Context) {
	jobServer := sc.js
	// Clear job store if necessary
	if sc.options.ClearJobStore {
		result, err := jobServer.jobStore.Remove(ctx, &gpss.JobStoreRemoveRequest{All: true})
		if err == nil {
			gpss.Glogger.Infof("%d jobs were removed from store. Failed to remove %d jobs.",
				len(result.RemovedIDs), len(result.FailedIDs))
		}
	}
}
