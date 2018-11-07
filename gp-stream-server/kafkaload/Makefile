depend:
	go get github.com/alecthomas/gometalinter
	gometalinter --install

lint: 
	gometalinter -s vendor ./...

unittest:
	mkdir -p /tmp/gpkafka_coverage
	ginkgo -v -gcflags "-l" -cover -covermode=count -coverprofile=/tmp/gpkafka_coverage/kafka_cov_unit
	ginkgo -v -gcflags "-l" -cover -covermode=count -coverprofile=/tmp/gpkafka_coverage/kafka_cov_format_unit format
	ginkgo -v -gcflags "-l" -cover -covermode=count -coverprofile=/tmp/gpkafka_coverage/kafka_cov_common_unit common

test: unittest
	mkdir -p /tmp/gpkafka_coverage
	rm -f /tmp/gpkafka_coverage/kafka_cov_e2e_*
	ginkgo end2end
	ginkgo end2end/cli
	echo 'mode: count' > kafka_coverage_full
	tail -q -n +2 /tmp/gpkafka_coverage/kafka_cov* >> kafka_coverage_full
test_coverage: lint unittest
	@echo "**********************************************************************"
	@echo "IMPORTANT: This tests require kafka and database cluster."
	@echo "kafka_path/bin is required in 'PATH' env"
	@echo ""
	@echo "External table has a known issue on OSX. To run this tests on OSX: "
	@echo "  1. setup a remote cluster"
	@echo "  2. setup SSH port forwarding using one of following methods."
	@echo "    a. Forward PGPORT(15432) only:"
	@echo "       ssh -L15432:127.0.0.1:15432 gpadmin@dev2"
	@echo "       Also add hostname IP address in /etc/hosts on dev2"
	@echo "    b. Forward both PGPORT(15432) and gpfdist port(8080)"
	@echo "       ssh -L15432:127.0.0.1:15432 -R8080:127.0.0.1:8080 gpadmin@dev2"
	@echo "       Also need to add 'LOCAL_HOSTNAME: 127.0.0.1' to INPUT section" 
	@echo "       in all test config files"
	@echo "**********************************************************************"

	mkdir -p /tmp/gpkafka_coverage
	rm -f /tmp/gpkafka_coverage/kafka_cov_e2e_*
	ginkgo end2end
	echo 'mode: count' > kafka_coverage_full
	tail -q -n +2 /tmp/gpkafka_coverage/kafka_cov* >> kafka_coverage_full
