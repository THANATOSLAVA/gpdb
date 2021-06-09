#Build gpfmt_protobuf.so
add_library(protobuf_fmt MODULE
    gpfmt_protobuf.cpp
    protobuf_read.cpp
    data.pb.cc)
set_target_properties(protobuf_fmt
    PROPERTIES
    OUTPUT_NAME "gpfmt_protobuf"
    PREFIX ""
    C_STANDARD 99)
if (dep_AUTO_BUILD)
    add_dependencies(protobuf_fmt protobuf)
endif()
target_include_directories(protobuf_fmt PRIVATE ${dep_INCLUDE_DIR})
target_link_libraries(protobuf_fmt PRIVATE ${dep_LIB_DIR}/libprotobuf.a)
if (APPLE)
    target_link_options(protobuf_fmt PRIVATE -bundle_loader ${PG_BIN_DIR}/postgres)
endif()

# Install
install (
  TARGETS protobuf_fmt
  DESTINATION ${PG_PKG_LIB_DIR}
)

# Test data generator
# NOTE: Why do we need LD_LIBRARY_PATH=? That is from build_gpss_gpkafka.bash
set(protobuf_datagen_SRCS generator.go)
set(protobuf_datagen_DIR ${CMAKE_CURRENT_BINARY_DIR})
set(protobuf_datagen_EXE ${protobuf_datagen_DIR}/protobuf_datagen)
add_custom_target(protobuf_datagen
    COMMAND LD_LIBRARY_PATH= go build -o ${protobuf_datagen_EXE} ${protobuf_datagen_SRCS}
    WORKING_DIRECTORY ${CMAKE_CURRENT_SOURCE_DIR}/generator/
    COMMENT "Building protobuf test data generator")

# Generate test data
add_custom_target(gen_test_data_protobuf
    COMMAND ${CMAKE_COMMAND} -E env PATH=${protobuf_datagen_DIR}:$ENV{PATH} ./generate_data.sh
    WORKING_DIRECTORY ${CMAKE_CURRENT_SOURCE_DIR}
    COMMENT "Generating protobuf test data")
add_dependencies(gen_test_data_protobuf protobuf_datagen)
add_dependencies(gen_test_data gen_test_data_protobuf)
