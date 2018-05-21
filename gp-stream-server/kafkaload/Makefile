depend:
	go get github.com/alecthomas/gometalinter
	gometalinter --install

lint: 
	gometalinter -s vendor ./...

unittest:
	ginkgo

test: lint unittest
	@echo "******************************************************************"
	@echo "IMPORTANT: This tests require kafka and database cluster."
	@echo "kafka_path/bin is required in 'PATH' env"
	@echo ""
	@echo "External table has a known issue on OSX. To run this tests on OSX: "
	@echo "  1. setup a remote cluster."
	@echo "  2. setup SSH port forwarding. e.g. ssh -L15432:127.0.0.1:15432 gpadmin@dev2"
	@echo "  3. add hostname IP address in /etc/hosts"
	@echo "  this will forward local 15432 port to remote host(dev2)."
	@echo "******************************************************************"
	ginkgo end2end
