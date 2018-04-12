depend:
	go get github.com/alecthomas/gometalinter
	gometalinter --install

lint: 
	gometalinter -s vendor ./...

proto:
	make -C proto

build:
	go build -o gpss

test: lint
	cd controller && ginkgo -v -gcflags "-l" -cover -coverprofile=c.out

mockgen:
	mockgen -source controller/session_manager.go -destination controller/session_manager_mock.go

coverage: test
	cd controller && go tool cover -html=c.out

.PHONY: proto test

