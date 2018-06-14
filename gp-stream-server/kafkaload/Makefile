depend:
	go get github.com/alecthomas/gometalinter
	gometalinter --install

lint: 
	gometalinter -s vendor ./...

unittest:
	mkdir -p coverage
	ginkgo -v -gcflags "-l" -cover -covermode=count -coverprofile=coverage/kafka_cov_unit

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

	mkdir -p coverage
	rm -f coverage/kafka_cov_e2e_*
	ginkgo end2end
	ginkgo end2end/command
	echo 'mode: count' > kafka_coverage_full
	tail -q -n +2 coverage/kafka_cov* >> kafka_coverage_full
