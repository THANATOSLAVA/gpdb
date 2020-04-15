#Build gpfmt_protobuf.so
add_library(protobuf_fmt SHARED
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

# Regress tests
RegressTarget_Add(installcheck_protobuf_fmt
    REGRESS
    setup correct_oneline incorrect_magic_number correct_3int
    incorrect_3int_overflow correct_bool huge_rows huge_column
    array_type bytea_type float_type
    double_type money_type correct_numeric
    incorrect_numeric_overflow uuid_type correct_string
    incorrect_string xml_type point_type lseg_type
    box_type path_type polygon_type circle_type
    correct_bit incorrect_bit correct_json incorrect_json
    interval_type time_type timetz_type timestamp_tz_type
    timestamp_boundary timestamp_without_tz_type
    correct_cidr incorrect_cidr correct_inet incorrect_inet
    correct_macaddr incorrect_macaddr correct_null
    error_limit incorrect_illegal_type_int
    incorrect_illegal_type_float incorrect_illegal_type_bytea
    incorrect_illegal_type_timestamp incorrect_column_count_mismatch
    INIT_FILE init_file
    INPUT_DIR input
    OUTPUT_DIR output${GP_MAJOR_VERSION}
    DATA_DIR data)
add_dependencies(installcheck installcheck_protobuf_fmt)
