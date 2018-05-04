
depend:
	go get github.com/alecthomas/gometalinter
	gometalinter --install
build:
	go build -o kafkaloader

lint: 
	gometalinter -s vendor ./...

test: build lint
	ginkgo ./config && ginkgo end2end
