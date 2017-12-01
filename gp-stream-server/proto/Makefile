# As data.proto and gpss.proto are in same directory,
# and data.proto is imported by gpss.proto,
# so have to run protoc under this directory, otherwise
# protoc will report import path error.

proto:
	protoc --go_out=plugins=grpc:../api *.proto
	protoc --cpp_out=../protobuf_fmt data.proto

.PHONY: proto
