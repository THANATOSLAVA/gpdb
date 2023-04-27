test:
	cd udf_transformer && ginkgo -v
	cd plugin && ginkgo -v
	cd dataapi_put && ginkgo -v
	cd dataapi && ginkgo -v
	cd ssl && ginkgo -v
	cd noreuse && ginkgo -v
	cd file/load && ginkgo -v -- -type=separate
	cd file/load && ginkgo -v -- -type=load
	cd s3 && ginkgo -v -- -type=separate
	cd s3 && ginkgo -v -- -type=load
	cd file/retry && ginkgo -v
	cd kafka/load && ginkgo -v
	cd kafka/load && ginkgo -v -- -consumer=highlevel
	cd kafka/schedule && ginkgo -v
	cd resume_jobs && ginkgo -v
	cd cli && ginkgo -v
ifneq ($(GPDB_MAJOR_VERSION), gpdb7)
	cd dbclient_ssl && ginkgo -v
ifneq ($(findstring ubuntu,$(TARGET_OS)),ubuntu)
	cd kafka/pgbouncer && ginkgo -v
endif
endif
