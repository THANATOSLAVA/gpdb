depend:
	go get github.com/alecthomas/gometalinter
	gometalinter --install

lint: 
	gometalinter -s vendor ./...

test: lint
	ginkgo && ginkgo end2end
