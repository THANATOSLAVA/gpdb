# As data.proto and gpss.proto are in same directory,
# and data.proto is imported by gpss.proto,
# so have to run protoc under this directory, otherwise
# protoc will report import path error.

default: proto

job:
	protoc --proto_path=. --go_opt=paths=source_relative public.proto --go_out=plugins=grpc:./go/ job.proto

management:
	protoc --go_out=plugins=grpc:./go/ management.proto

data:
	protoc --go_out=plugins=grpc:./go data.proto

datac:
	# generate c api
	protoc --cpp_out=./c data.proto

gpss:
	protoc --go_out=plugins=grpc:./go gpss.proto

public:
	protoc --go_out=plugins=grpc:./go public.proto

cluster:
	protoc --go_out=plugins=grpc:./go cluster.proto

proto: job management gpss data datac public cluster

.PHONY: proto job management gpss data datac public cluster
