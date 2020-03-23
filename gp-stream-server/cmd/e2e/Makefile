test:
	cd ssl && ginkgo -v
	cd noreuse && ginkgo -v
	cd file/load && ginkgo -v -- -type=separate
	cd file/load && ginkgo -v -- -type=load
	cd file/retry && ginkgo -v
