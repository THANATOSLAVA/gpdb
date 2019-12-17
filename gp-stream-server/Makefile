GPSS_PKG := github.com/pivotal/gp-stream-server
VERSION := $(shell ./getversion)
LDFLAGS := -X "$(GPSS_PKG)/version.Version=$(VERSION)"

depend:
	go get github.com/alecthomas/gometalinter
	gometalinter --install

lint: 
	gometalinter -s vendor --deadline=300s ./...

proto:
	make -C server/api/proto

extension:
	$(MAKE) -C extensions
	$(MAKE) -C extensions install

doc:
	go run ./entry/doc.go -gpssdir ./doc/gpss -gpssclidir ./doc/gpsscli -gpkafkadir ./doc/gpkafka

gpsscli:
	cd cli && go build -ldflags '$(LDFLAGS)' -o gpsscli

gpkafka:
	go build -ldflags '$(LDFLAGS)' -o gpkafka ./entry/gpkafka

gpss: gpsscli
	go build -ldflags '$(LDFLAGS)' -o gpss ./entry/gpss

fileloader:
	cd fileloader && go build -o fileloader

gpsscov: gpsscli
	go test -c -covermode=atomic -coverpkg ./kafkaload/ -ldflags '$(LDFLAGS)' -race -o gpss.test ./entry/gpss/

gpkafkatest:
	cd cmd/e2e/gpkafka && ginkgo -v

kafkatest: gpkafkatest
	$(MAKE) -C kafkaload test
	cd cmd/e2e/fileload && ginkgo -v
	cd cmd/e2e/fileload && ginkgo -v -- -type=cli

unittest:
	cd cmd  && ginkgo -v -gcflags "-l" -cover -coverprofile=c.out -race
	cd cmd/e2e/testutil && ginkgo -v
	cd server/controller && ginkgo -v -gcflags "-l" -cover -coverprofile=c.out -race
	cd server/engine/ext && ginkgo -v -gcflags "-l" -cover -coverprofile=c.out -race
	cd server/controller/executor && ginkgo -v -gcflags "-l" -cover -coverprofile=c.out -race
	cd utils/gpfdist && ginkgo -v -gcflags "-l" -cover -coverprofile=c.out -race
	cd utils/flow && ginkgo -v -gcflags "-l" -cover -coverprofile=c.out -race
	cd utils/util && ginkgo -v -gcflags "-l" -cover -coverprofile=c.out -race
	cd common && ginkgo -v -gcflags "-l" -cover -coverprofile=c.out -race
	cd common/jobconfig && ginkgo -v -gcflags "-l" -cover -coverprofile=c.out -race
	cd common/jobconfig/shared && ginkgo -v
	cd common/jobconfig/kafkaconfig && ginkgo -v -gcflags "-l" -cover -coverprofile=c.out -race
	cd common/jobconfig/fileconfig && ginkgo -v -gcflags "-l" -cover -coverprofile=c.out -race

regress:
	$(MAKE) -C test/regress/client build
	cp -rf cert test/regress/cert
	$(MAKE) -C test/regress/client installcheck

end2end:
	cd server && ginkgo -v end2end
	cd server && ginkgo -v end2end/gpss_config_test
	cd server && ginkgo -v end2end_randomext

dbtest:
	cd utils/db && ginkgo -v -gcflags "-l" -cover -coverprofile=c.out
	cd utils/exttable && ginkgo -v -gcflags "-l" -cover -coverprofile=c.out

mockgen:
	mockgen -source utils/flow/flow.go -destination utils/flow/flow_mock.go -package flow
	mockgen -source utils/db/db_operation.go -destination utils/db/db_operation_mock.go -package db
	mockgen -source utils/gpfdist/gpfdist_fasthttp.go -destination utils/gpfdist/gpfdist_mock.go -package gpfdist
	mockgen -source server/controller/session_manager.go -destination server/controller/session_manager_mock.go -package controller
	mockgen -source server/controller/check_request_helper.go -destination server/controller/check_request_helper_mock.go -package controller
	mockgen -source server/controller/server_helper.go -destination server/controller/server_helper_mock.go -package controller
	mockgen -source kafkaload/kafkareader.go -destination kafkaload/kafkareader_mock.go -package kafkaload

coverage: unittest
	cd server/controller && go tool cover -html=c.out

clean:
	rm -f gpss gpsscli debug
	$(MAKE) -C extensions clean

.PHONY: proto unittest fileloader gpss gpsscli gpkafka doc

