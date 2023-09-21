package cluster

import (
	"context"
	v3 "go.etcd.io/etcd/client/v3"
	"go.etcd.io/etcd/client/v3/concurrency"
	"sync"
	"time"
)

var _ SessionHandler = (*Coordinator)(nil)

type Coordinator struct {
	mu             sync.Mutex
	instanceId     string
	path           Path
	configInformer *ConfigInformer
	etcd           *v3.Client
	coordinatorId  string
}

func (c *Coordinator) Connected(session *concurrency.Session) error {
	ctx := sessionContext(session)
	election := concurrency.NewElection(session, c.path.Coordinator())
	// start to campaign coordinator
	go c.campaign(ctx, election)
	// watch coordinator changes
	go c.watchCoordinator(ctx, election)
	return nil
}

func (c *Coordinator) IsCoordinator() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.coordinatorId == c.instanceId
}

func (c *Coordinator) campaign(ctx context.Context, election *concurrency.Election) {
	log.Infof("start campaigning coordinator")
	// as long as session is not expired, try to campaign coordinator
	for ctx.Err() == nil {
		// block until we become leader or encounter some errors
		err := election.Campaign(ctx, c.instanceId)
		if err != nil {
			log.Errorf("error campaign coordinator, err:%v", err)
			time.Sleep(time.Second)
			continue
		}
		response, err := election.Leader(context.Background())
		if err != nil || len(response.Kvs) == 0 {
			log.Errorf("error get current coordinator, err:%v", err)
			time.Sleep(time.Second)
			continue
		}
		// we're leader now, quit campaigning
		if c.instanceId == string(response.Kvs[0].Value) {
			break
		}
	}
	log.Infof("stop campaigning coordinator")
}

// watchCoordinator watches coordinator updates, and update c.coordinatorId
func (c *Coordinator) watchCoordinator(ctx context.Context, election *concurrency.Election) {
	log.Infof("start watching coordinator")
	ch := election.Observe(ctx)
	// ch will be closed if ctx is canceled
	for response := range ch {
		if len(response.Kvs) == 0 {
			continue
		}
		if c.updateCoordinatorId(string(response.Kvs[0].Value)) {
			go c.periodicInspection(ctx)
		}
	}
	// maybe our session is expired, we don't know who is coordinator now
	// so unset coordinator until session is reconnected
	c.updateCoordinatorId("")
	log.Infof("stop watching coordinator")
}

func (c *Coordinator) updateCoordinatorId(coordinatorId string) bool {
	if coordinatorId != "" {
		log.Infof("[cluster event] coordinator changed, coordinator:%s", coordinatorId)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	current := c.coordinatorId
	c.coordinatorId = coordinatorId
	if current == c.instanceId && coordinatorId != c.instanceId {
		// we're coordinator before update and will lose coordinator after update
		log.Infof("[cluster event] instance is demoted to worker")
		return false
	} else if current != c.instanceId && coordinatorId == c.instanceId {
		// we're not coordinator before update and will become coordinator after update
		log.Infof("[cluster event] instance is promoted to coordinator")
		return true
	}
	return false
}

func (c *Coordinator) periodicInspection(ctx context.Context) {
	ch := c.etcd.Watch(ctx, c.path.Cluster(), v3.WithPrefix())
	for {
		if !c.IsCoordinator() {
			log.Infof("stop periodic inspection")
			return
		}
		log.Infof("start periodic inspection")

		// TODO coordinator inspection tasks in next pr

		schedulerInspectionInterval := c.configInformer.GetIntConfig(ConfigSchedulerInspectionInterval)
		select {
		case <-ctx.Done():
		case <-time.After(time.Duration(schedulerInspectionInterval) * time.Second):
		case wr := <-ch:
			if wr.Err() != nil {
				log.Errorf("error watch cluster events, err:%v", wr.Err())
				ch = c.etcd.Watch(ctx, c.path.Cluster(), v3.WithPrefix())
				continue
			}
		}
	}
}

func NewCoordinator(instanceId string, path Path, configInformer *ConfigInformer, etcd *v3.Client) *Coordinator {
	return &Coordinator{instanceId: instanceId, path: path, configInformer: configInformer, etcd: etcd}
}
