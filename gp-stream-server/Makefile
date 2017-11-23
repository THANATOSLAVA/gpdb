proto:
	make -C proto

build:
	go build -o gpss

test:
	cd controller && ginkgo -gcflags "-l" -cover -coverprofile=c.out

coverage: test
	cd controller && go tool cover -html=c.out

.PHONY: proto
