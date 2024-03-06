GPSS_PKG := github.com/pivotal/gp-stream-server
VERSION := $(shell ./getversion)
LDFLAGS := -X "$(GPSS_PKG)/version.Version=$(VERSION)"
GOPATH := $(shell go env GOPATH)

BRANCH ?= $(shell git rev-parse --abbrev-ref HEAD)
DEV_PIPELINE_NAME = gpss-dev-${BRANCH}-${USER}

list:
	@sh -c "$(MAKE) -p no_targets__ 2>/dev/null | \
	awk -F':' '/^[a-zA-Z0-9][^\$$#\/\\t=]*:([^=]|$$)/ {split(\$$1,A,/ /);for(i in A)print A[i]}' | \
	grep -v Makefile | \
	grep -v '%' | \
	grep -v '__\$$' | \
	sort -u"

prepare:
	go mod vendor

depend:
	curl -sSfL https://raw.githubusercontent.com/golangci/golangci-lint/master/install.sh | sh -s -- -b $(go env GOPATH)/bin v1.52.2

lint:
	golangci-lint run

proto:
	make -C server/api/proto

extension:
	$(MAKE) -C extensions
	$(MAKE) -C extensions install

doc:
	go run ./entry/doc.go -gpssdir ./doc/gpss -gpssclidir ./doc/gpsscli -gpkafkadir ./doc/gpkafka

gpsscli:
	go build -ldflags '$(LDFLAGS)' -o gpsscli ./entry/gpsscli

gpkafka:
	go build -ldflags '$(LDFLAGS)' -o gpkafka ./entry/gpkafka

gpss: gpsscli
	go build -ldflags '$(LDFLAGS)' -o gpss ./entry/gpss

plugin:
	go build -ldflags '$(LDFLAGS)' -buildmode=plugin -o simple-transformer.so ./plugin/plugins/simple_transformer.go

quick: gpss gpsscli gpkafka
	$(MAKE) -C extensions quick

installquick: 
	$(MAKE) -C extensions installquick

fileloader:
	cd fileloader && go build -o fileloader

gpsscov: gpsscli
	go test -c -covermode=atomic -coverpkg ./... -ldflags '$(LDFLAGS)' -race -o gpss.test ./entry/gpss/

gpkafkatest:
	cd cmd/e2e/gpkafka && ginkgo -v

cmde2e:
	$(MAKE) -C cmd/e2e test

kafkatest: gpkafkatest
	$(MAKE) -C kafkaload test

unittest:
	cd cmd  && ginkgo -v -gcflags "-l" -cover -coverprofile=c.out -race
	cd cmd/e2e/testutil && ginkgo -v
	cd server/controller && ginkgo -v -gcflags "-l" -cover -coverprofile=c.out -race
	cd server/engine/ext && ginkgo -v -gcflags "-l" -cover -coverprofile=c.out -race
	cd server/engine/executor && ginkgo -v -gcflags "-l" -cover -coverprofile=c.out -race
	cd server/format && ginkgo -v -gcflags "-l" -cover -coverprofile=c.out -race
	cd utils/gpfdist && ginkgo -v -gcflags "-l" -cover -coverprofile=c.out -race
	cd utils/flow && ginkgo -v -gcflags "-l" -cover -coverprofile=c.out -race
	cd utils/util && ginkgo -v -gcflags "-l" -cover -coverprofile=c.out -race
	cd common && ginkgo -v -gcflags "-l" -cover -coverprofile=c.out -race
	cd common/jobconfig && ginkgo -v -gcflags "-l" -cover -coverprofile=c.out -race
	cd common/jobconfig/shared && ginkgo -v
	cd common/jobconfig/kafkaconfig && ginkgo -v -gcflags "-l" -cover -coverprofile=c.out -race
	cd common/jobconfig/fileconfig && ginkgo -v -gcflags "-l" -cover -coverprofile=c.out -race
	cd common/jobconfig/dataconfig && ginkgo -v -gcflags "-l" -cover -coverprofile=c.out -race
	cd services && ginkgo -v
	cd parse && ginkgo -v
	cd event && ginkgo -v
	cd listener && ginkgo -v
	cd manager && ginkgo -v
	cd cluster && ginkgo -v

end2end:
	cd server && ginkgo -v end2end

dbtest:
	cd utils/db && ginkgo -v -gcflags "-l" -cover -coverprofile=c.out
	cd utils/exttable && ginkgo -v -gcflags "-l" -cover -coverprofile=c.out

mockgen:
	mockgen -source server/engine/load_engine.go -destination mocks/load_engine_mock.go -package mock

	# todo keep interfaces and implemetations separate
	mockgen -self_package="github.com/pivotal/gp-stream-server/utils/flow" -source utils/flow/flow.go -destination mocks/flow_mock.go -package mock
	mockgen -self_package="github.com/pivotal/gp-stream-server/utils/db" -source utils/db/contract.go -destination mocks/db_operation_mock.go -package mock
	mockgen -package controller -self_package="github.com/pivotal/gp-stream-server/server/controller"  -source server/controller/contract.go -destination server/controller/contract_mock.go
	mockgen -source server/loader/kafkaload/kafkareader.go -destination mocks/kafkareader_mock.go -package mock
	mockgen -source server/engine/executor/executor.go -destination mocks/executor_mock.go -package mock
	mockgen -source server/format/format.go -destination mocks/format_mock.go -package mock

	mockgen -package mock -destination mocks/shadow_mock.go github.com/pivotal/gp-stream-server IntelligenceService
	mockgen -package mock -destination mocks/job_collect_mock.go github.com/pivotal/gp-stream-server JobCollectService
	mockgen -package mock -destination mocks/job_store_mock.go github.com/pivotal/gp-stream-server JobStoreService
	mockgen -package mock -destination mocks/job_mock.go github.com/pivotal/gp-stream-server Job
	mockgen -package mock -destination mocks/ext_chan_mock.go github.com/pivotal/gp-stream-server ExternalTableChannelService
	mockgen -package mock -destination mocks/manager_mock.go github.com/pivotal/gp-stream-server/manager ManageInterface
	mockgen -package mock -destination mocks/jobservice_dryrunserver_mock.go github.com/pivotal/gp-stream-server/server/api/proto/go JobService_DryrunServer
	mockgen -package mock -destination mocks/source_reader_mock.go github.com/pivotal/gp-stream-server/server/loader/common SourceReader
	mockgen -package mock -destination mocks/delegated_foreign_source_job_mock.go -source server/loader/common/foreign_source_job.go -mock_names Job=DelegatedForeignSourceJob
	mockgen -package mock -destination mocks/delegated_foreign_target_job_mock.go -source server/loader/common/foreign_target_job.go -mock_names Job=DelegatedForeignTargetJob


coverage: unittest
	cd server/controller && go tool cover -html=c.out

clean:
	rm -f gpss gpsscli debug
	$(MAKE) -C extensions clean

gpssgen:
	go install ./entry/gpssgen/interface.go
	mv $(GOPATH)/bin/interface $(GOPATH)/bin/gpssgen

set-dev:
ifndef GPSS_GITHUB_ACCESS_TOKEN
	$(info usage: GPSS_GITHUB_ACCESS_TOKEN=<your github access token> make set-dev)
	$(error GPSS_GITHUB_ACCESS_TOKEN is undefined.)
endif
	fly -t client set-pipeline \
		-c concourse/pipelines/dev.yml \
		-p $(DEV_PIPELINE_NAME) \
		-v gpss-git-branch=$(BRANCH) \
		-v github-access-token=${GPSS_GITHUB_ACCESS_TOKEN}

destroy-dev:
	fly -t client destroy-pipeline  \
		-p $(DEV_PIPELINE_NAME)

clean-log:
	find ./cmd ./server ./utils ./kafkaload ./services -name "*.log" -type f -delete
	find ./common ./cmd ./server ./utils ./kafkaload ./services -name "*.out" -type f -delete

.PHONY: proto unittest fileloader gpss gpsscli gpkafka plugin doc list clean-log

