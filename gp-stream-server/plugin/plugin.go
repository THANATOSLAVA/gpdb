package plugin

import (
	"context"
	common "github.com/greenplum-db/gp-stream-server-plugin"
	"github.com/greenplum-db/gp-stream-server-plugin/transformer"
	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	"github.com/pivotal/gp-stream-server/services"
	"github.com/sirupsen/logrus"
	"plugin"
	"sync"
)

var _ Transformer = (*DefaultTransformerImpl)(nil)
var _ transformer.TransformContext = (*DefaultTransformerContextImpl)(nil)
var _ common.BaseContext = (*BaseContextImpl)(nil)

type Transformer interface {
	// GetPath returns the dynamic link library path which implements the transformer plugin
	GetPath() string

	// GetOnInitFunc returns the init function of the transformer plugin
	GetOnInitFunc() func(ctx common.BaseContext) error

	// GetTransformFunc returns the transform function of the transformer plugin
	GetTransformFunc() func(ctx transformer.TransformContext)
}

type DefaultTransformerImpl struct {
	Path      string
	Transform func(ctx transformer.TransformContext)
	OnInit    func(ctx common.BaseContext) error
}

func (t *DefaultTransformerImpl) GetPath() string {
	return t.Path
}

func (t *DefaultTransformerImpl) GetOnInitFunc() func(ctx common.BaseContext) error {
	return t.OnInit
}

func (t *DefaultTransformerImpl) GetTransformFunc() func(ctx transformer.TransformContext) {
	return t.Transform
}

type BaseContextImpl struct {
	properties map[string]string
	logger     logrus.FieldLogger
}

func (b *BaseContextImpl) GetLogger() logrus.FieldLogger {
	if b.logger == nil {
		return gpss.Glogger
	}
	return b.logger
}

func (b *BaseContextImpl) SetLogger(logger logrus.FieldLogger) {
	b.logger = logger
}

func (b *BaseContextImpl) GetProperties() map[string]string {
	return b.properties
}

func (b *BaseContextImpl) SetProperties(properties map[string]string) {
	b.properties = properties
}

type DefaultTransformerContextImpl struct {
	BaseContextImpl
	input  []byte
	output []byte
	status transformer.TransformStatus
	err    error
}

func (d *DefaultTransformerContextImpl) GetInput() []byte {
	return d.input
}

func (d *DefaultTransformerContextImpl) SetInput(input []byte) {
	d.input = input
}

func (d *DefaultTransformerContextImpl) GetTransformStatus() transformer.TransformStatus {
	return d.status
}

func (d *DefaultTransformerContextImpl) SetTransformStatus(status transformer.TransformStatus) {
	d.status = status
}

func (d *DefaultTransformerContextImpl) GetOutput() []byte {
	return d.output
}

func (d *DefaultTransformerContextImpl) SetOutput(output []byte) {
	d.output = output
}

func (d *DefaultTransformerContextImpl) GetError() error {
	return d.err
}

func (d *DefaultTransformerContextImpl) SetError(err error) {
	d.err = err
}

// pluginMutex is a mutex to guard transformerPlugins
var pluginMutex sync.RWMutex

var transformerPlugins = map[string]Transformer{}

// QueryTransformer queries transformer by its path from current transformer registry
func QueryTransformer(path string) Transformer {
	pluginMutex.RLock()
	defer pluginMutex.RUnlock()
	if transformer, ok := transformerPlugins[path]; ok {
		return transformer
	} else {
		return nil
	}
}

// AddTransformer adds a transformer to current transformer registry
func AddTransformer(ctx context.Context, c *shared.ConfigTransformer) (Transformer, error) {
	pluginMutex.Lock()
	defer pluginMutex.Unlock()
	logger := services.ContextEffectiveLogger(ctx)
	// transformer already exists
	if t, ok := transformerPlugins[c.Path]; ok {
		return t, nil
	}

	// start to load transformer from c.Path
	logger.Infof("try to load transformer from %v", c.Path)
	plug, err := plugin.Open(c.Path)
	if err != nil {
		logger.Errorf("error load transformer from %v, err: %v", c.Path, err)
		return nil, transformer.ErrorTransformerLoad
	}

	// look up transform function
	logger.Infof("try to look up transform function: %v", c.Transform)
	transformFunc, err := plug.Lookup(c.Transform)
	if err != nil {
		logger.Errorf("error look up transform function %v, err: %v", c.Transform, err)
		return nil, transformer.ErrorTransformerLoad
	}

	logger.Infof("look up transform function: %v success", c.Transform)
	if _, ok := transformFunc.(func(ctx transformer.TransformContext)); !ok {
		logger.Errorf("error look up transform function %v, "+
			"transform function should be declared as [ func(ctx transformer.TransformContext) ]", c.Transform)
		return nil, transformer.ErrorTransformerLoad
	}

	t := &DefaultTransformerImpl{
		Path:      c.Path,
		Transform: transformFunc.(func(ctx transformer.TransformContext)),
	}

	// initialize
	if c.OnInit != "" {
		initFunc, err := plug.Lookup(c.OnInit)
		if err != nil {
			logger.Errorf("error look up init function %v, err: %v", c.OnInit, err)
			return nil, transformer.ErrorTransformerLoad
		}
		if _, ok := initFunc.(func(ctx common.BaseContext) error); !ok {
			logger.Errorf("error look up init function %v, "+
				"init function should be declared as [ func(ctx common.BaseContext) error ]", c.OnInit)
			return nil, transformer.ErrorTransformerLoad
		}
		t.OnInit = initFunc.(func(ctx common.BaseContext) error)
		logger.Infof("start to invoke init function for transformer")
		err = t.OnInit(&BaseContextImpl{properties: c.Properties})
		if err != nil {
			logger.Errorf("error invoke init function for transformer, err: %v", err)
			return nil, transformer.ErrorTransformerInit
		}
	}
	transformerPlugins[c.Path] = t
	return t, nil
}
