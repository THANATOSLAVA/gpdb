test:
	cd ssl && ginkgo -v
	cd noreuse && ginkgo -v
	cd fileload && ginkgo -v -- -type=separate
	cd fileload && ginkgo -v -- -type=load
	cd file/retry && ginkgo -v
