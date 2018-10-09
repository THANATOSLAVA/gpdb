depend:
	go get github.com/alecthomas/gometalinter
	gometalinter --install

lint: 
	gometalinter -s vendor ./...

proto:
	make -C server/api/proto

extension:
	$(MAKE) -C extensions
	$(MAKE) -C extensions install

gpkafka:
	./generate_version.sh
	go build -tags "gpkafkaload" -o gpkafka

gpss:
	./generate_version.sh
	go build -tags "gpss" -o gpss

fileloader:
	cd fileloader && go build -o fileloader

gpkafkacov:
	go test -tags "gpkafkaload" -c -covermode=count -coverpkg ./kafkaload/ -o gpkafka.test

kafkatest: gpkafkacov
	$(MAKE) -C kafkaload test

unittest: mockgen
	cd server/controller && ginkgo -v -gcflags "-l" -cover -coverprofile=c.out
	cp -r cert utils/gpfdist/
	cd utils/gpfdist && ginkgo -v -gcflags "-l" -cover -coverprofile=c.out

regress: gpss 
	$(MAKE) -C test/regress/client build
	cp -rf cert test/regress/cert
	$(MAKE) -C test/regress/client installcheck

end2end: gpss 
	cd server && ginkgo end2end

dbtest:
	cd utils/db && ginkgo -v -gcflags "-l" -cover -coverprofile=c.out
	cd utils/exttable && ginkgo -v -gcflags "-l" -cover -coverprofile=c.out

mockgen:
	mockgen -source utils/flow/flow.go -destination utils/flow/flow_mock.go -package flow
	mockgen -source server/controller/session_manager.go -destination server/controller/session_manager_mock.go -package controller -aux_files flow=utils/flow/flow.go
	mockgen -source server/controller/check_request_helper.go -destination server/controller/check_request_helper_mock.go -package controller
	mockgen -source utils/db/db_operation.go -destination utils/db/db_operation_mock.go -package db
	mockgen -source kafkaload/kafkareader.go -destination kafkaload/kafkareader_mock.go -package kafkaload

coverage: unittest
	cd server/controller && go tool cover -html=c.out

clean:
	rm -f gpss gpkafka debug
	$(MAKE) -C extensions clean

.PHONY: proto unittest fileloader gpss gpkafka

