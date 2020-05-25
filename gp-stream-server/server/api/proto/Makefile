# As data.proto and gpss.proto are in same directory,
# and data.proto is imported by gpss.proto,
# so have to run protoc under this directory, otherwise
# protoc will report import path error.

default: proto

jobproto:
	protoc --go_out=plugins=grpc:./go/job job.proto

proto: jobproto
	# generate golang api
	protoc --go_out=plugins=grpc:./go data.proto
	protoc --go_out=plugins=grpc:./go gpss.proto

	# generate c api
	protoc --cpp_out=./c data.proto

	# generate java api
	# cd java && mvn install

	# generate python api
	#protoc --python_out=./python *.proto
.PHONY: proto jobproto
