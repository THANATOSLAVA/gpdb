test:
	cd autofill && ginkgo -v --failFast
	cd cluster && ginkgo -v --failFast
	cd kafka/ldap && ginkgo -v --failFast
	cd udf_transformer && ginkgo -v --failFast
	cd plugin && ginkgo -v --failFast
	cd dataapi_put && ginkgo -v --failFast
	cd dataapi && ginkgo -v --failFast
	cd ssl && ginkgo -v --failFast
	cd noreuse && ginkgo -v --failFast
	cd file/load && ginkgo -v --failFast -- -type=separate
	cd file/load && ginkgo -v --failFast -- -type=load
	cd file/unload && ginkgo -v --failFast
	cd s3 && ginkgo -v --failFast -- -type=separate
	cd s3 && ginkgo -v --failFast -- -type=load
	cd file/retry && ginkgo -v --failFast
	cd kafka/load && ginkgo -v --failFast
	cd kafka/load && ginkgo -v --failFast -- -consumer=highlevel
	cd kafka/schedule && ginkgo -v --failFast
	cd resume_jobs && ginkgo -v --failFast
	cd cli && ginkgo -v --failFast
ifneq ($(GPDB_MAJOR_VERSION), gpdb7)
	cd dbclient_ssl && ginkgo -v --failFast
ifneq ($(findstring ubuntu,$(TARGET_OS)),ubuntu)
	cd kafka/pgbouncer && ginkgo -v --failFast
endif
endif