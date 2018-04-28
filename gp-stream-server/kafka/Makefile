
depend:
	go get github.com/alecthomas/gometalinter
	gometalinter --install
build:
	go build -o kafkaloader

lint: 
	gometalinter -s vendor ./...

test: lint
	ginkgo end2end && ginkgo ./config
