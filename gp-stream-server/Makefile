depend:
	go get github.com/alecthomas/gometalinter
	gometalinter --install

lint: 
	gometalinter -s vendor ./...

proto:
	make -C proto

build:
	go build -o gpss

test:
	cd controller && ginkgo -v -gcflags "-l" -cover -coverprofile=c.out

dbtest:
	cd controller/db_test && ginkgo -v -gcflags "-l" -cover -coverprofile=c.out

mockgen:
	mockgen -source controller/session_manager.go -destination controller/session_manager_mock.go -package controller
	mockgen -source controller/check_request_helper.go -destination controller/check_request_helper_mock.go -package controller
	mockgen -source controller/db/db_operation.go -destination controller/db/db_operation_mock.go -package db

coverage: test
	cd controller && go tool cover -html=c.out

.PHONY: proto test

