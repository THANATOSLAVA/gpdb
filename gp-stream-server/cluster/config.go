package cluster

import (
	gpss "github.com/pivotal/gp-stream-server"
	v3 "go.etcd.io/etcd/client/v3"
	"strconv"
	"sync"
)

var log = gpss.Glogger

type Config int

const (
	ConfigSessionTimeout Config = iota
	ConfigSchedulerGlobalReschedulingThreshold
	ConfigSchedulerInspectionInterval
	ConfigSchedulerJobLeaseTimeout
	ConfigInstanceRpcTimeout
)

func (c Config) String() string {
	switch c {
	case ConfigSessionTimeout:
		return "session.timeout"
	case ConfigSchedulerGlobalReschedulingThreshold:
		return "scheduler.global-rescheduling-threshold"
	case ConfigSchedulerInspectionInterval:
		return "scheduler.inspection-interval"
	case ConfigSchedulerJobLeaseTimeout:
		return "scheduler.job-lease-timeout"
	case ConfigInstanceRpcTimeout:
		return "instance.rpc-timeout"
	}
	panic("unknown config")
}

func (c Config) DefaultValue() string {
	switch c {
	case ConfigSessionTimeout:
		return "5"
	case ConfigSchedulerGlobalReschedulingThreshold:
		return "80"
	case ConfigSchedulerInspectionInterval:
		return "10"
	case ConfigSchedulerJobLeaseTimeout:
		return "10"
	case ConfigInstanceRpcTimeout:
		return "3"
	}
	panic("unknown config")
}

type ConfigInformer struct {
	mu      sync.Mutex
	configs map[string]string
	path    Path
	etcd    *v3.Client
}

func NewConfigInformer(etcd *v3.Client, path Path) (*ConfigInformer, error) {
	var (
		getResponse *v3.GetResponse
		err         error
	)
	if getResponse, err = etcd.Get(etcd.Ctx(), path.Configs(), v3.WithPrefix()); err != nil {
		return nil, err
	}
	configs := make(map[string]string)
	for _, kv := range getResponse.Kvs {
		var (
			k = string(kv.Key)
			v = string(kv.Value)
		)
		configs[k] = v
		log.Infof("initialize cluster config informer, add %s:%s", k, v)
	}
	informer := &ConfigInformer{
		configs: configs,
		path:    path,
		etcd:    etcd,
	}
	ch := informer.etcd.Watch(informer.etcd.Ctx(), informer.path.Configs(),
		v3.WithPrefix(), v3.WithRev(getResponse.Header.Revision+1))
	go informer.watch(ch)
	return informer, nil
}

func (informer *ConfigInformer) GetStringConfig(config Config) string {
	informer.mu.Lock()
	defer informer.mu.Unlock()
	if v, ok := informer.configs[informer.path.Config(config.String())]; ok {
		return v
	}
	return config.DefaultValue()
}

func (informer *ConfigInformer) GetIntConfig(config Config) int {
	var (
		v      = informer.GetStringConfig(config)
		result int64
		err    error
	)
	if result, err = strconv.ParseInt(v, 10, 64); err != nil {
		log.Errorf("illegal cluster config, config:%s, value:%s", config, v)
		log.Infof("use default config, config:%s, value:%s", config, config.DefaultValue())
		result, _ = strconv.ParseInt(config.DefaultValue(), 10, 64)
	}
	return int(result)
}

func (informer *ConfigInformer) watch(ch v3.WatchChan) {
	// when etcd client is closed, ch is closed too
	for wr := range ch {
		if wr.Err() != nil {
			log.Errorf("error watch configs, err:%v", wr.Err())
			return
		}
		informer.mu.Lock()
		for _, event := range wr.Events {
			k := string(event.Kv.Key)
			if event.Type == v3.EventTypeDelete {
				log.Infof("[cluster event] config deleted, %s", k)
				delete(informer.configs, k)
				continue
			}
			v := string(event.Kv.Value)
			log.Infof("[cluster event] config updated, %s:%s", k, v)
			informer.configs[k] = v
		}
		informer.mu.Unlock()
	}
}
