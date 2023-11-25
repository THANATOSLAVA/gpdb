cmake_minimum_required(VERSION 3.13)
# This need to be executed on the ABI testing CI where the compiler is not
# available. So the project NONE property is needed to pass the cmake
# generating phase.
project(gpss-extension-regress NONE)

include(${CMAKE_CURRENT_SOURCE_DIR}/../cmake/Gpdb.cmake)
include(${CMAKE_CURRENT_SOURCE_DIR}/../cmake/Regress.cmake)

# phony installcheck target
# Sub regress tests will be added to this target
add_custom_target(installcheck
    COMMENT "Running regress tests")

# protobuf_fmt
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
    INIT_FILE protobuf_fmt/init_file
    INPUT_DIR protobuf_fmt/input
    OUTPUT_DIR protobuf_fmt/output${GP_MAJOR_VERSION}
    DATA_DIR protobuf_fmt/data)
add_dependencies(installcheck installcheck_protobuf_fmt)

# avro_fmt
list(APPEND avro_regress_TARGETS
    avro_setup
    avro_two_records
    avro_two_records_deflate
    avro_two_records_lzma
    avro_two_records_snappy
    avro_two_batches
    avro_invalid_magic
    avro_invalid_data
    avro_error_limit
    avro_error_limit_data
    avro_bad_rows
    avro_bytes_field
    avro_huge_data
    avro_early_eof
    # standalone schema
    avro_two_records_ss
    avro_two_batches_ss
    avro_invalid_magic_ss
    avro_early_eof_ss
    avro_invalid_data_ss
    avro_error_limit_ss
    avro_error_limit_data_ss
    avro_huge_data_ss
    avro_bad_rows_ss
    avro_invalid_schema_ss)
set(avro_regress_DIR gpfmt_gpss/regress/avro_fmt)
RegressTarget_Add(installcheck_avro_fmt
    REGRESS ${avro_regress_TARGETS}
    INIT_FILE ${avro_regress_DIR}/init_file
    DATA_DIR ${avro_regress_DIR}/data
    INPUT_DIR ${avro_regress_DIR}/input
    OUTPUT_DIR ${avro_regress_DIR}/output${GP_MAJOR_VERSION})
add_dependencies(installcheck installcheck_avro_fmt)

# binary_fmt
list(APPEND binary_regress_TARGETS
    setup
    valid_data
    invalid_magic
    not_bytea_column
    zero_length_data
    error_rows)
set(binary_regress_DIR gpfmt_gpss/regress/binary_fmt)
RegressTarget_Add(installcheck_binary_fmt
    REGRESS ${binary_regress_TARGETS}
    INIT_FILE ${binary_regress_DIR}/init_file
    DATA_DIR ${binary_regress_DIR}/data
    INPUT_DIR ${binary_regress_DIR}/input
    OUTPUT_DIR ${binary_regress_DIR}/output${GP_MAJOR_VERSION})
add_dependencies(installcheck installcheck_binary_fmt)

# customfmt regress
list(APPEND customfmt_regress_TARGETS
    setup
    key_value
    key_only
    value_only
)
set(custom_regress_DIR gpfmt_gpss/regress/custom_fmt)
RegressTarget_Add(installcheck_custom_fmt
    REGRESS ${customfmt_regress_TARGETS}
    INIT_FILE ${custom_regress_DIR}/init_file
    DATA_DIR ${custom_regress_DIR}/data
    INPUT_DIR ${custom_regress_DIR}/input
    OUTPUT_DIR ${custom_regress_DIR}/output${GP_MAJOR_VERSION})
add_dependencies(installcheck installcheck_custom_fmt)


# delimiter_fmt
list(APPEND delimiter_regress_TARGETS
    setup
    delimiter_config
    error_header
    zero_column
    column_mismatch
    data_without_delimiter
    null_columns
    delimiter
    error_limit
    data_type
    large_column
    bad_rows
    huge_data
    without_quote
    with_quote
    header_length_smaller_than_real
    header_length_bigger_than_real)
set(delimiter_regress_DIR gpfmt_gpss/regress/delimiter_fmt)
RegressTarget_Add(installcheck_delimiter_fmt
    REGRESS ${delimiter_regress_TARGETS}
    INIT_FILE ${delimiter_regress_DIR}/init_file
    DATA_DIR ${delimiter_regress_DIR}/data
    INPUT_DIR ${delimiter_regress_DIR}/input
    OUTPUT_DIR ${delimiter_regress_DIR}/output${GP_MAJOR_VERSION})
add_dependencies(installcheck installcheck_delimiter_fmt)

# json_fmt
list(APPEND json_regress_TARGETS
    setup
    json_with_newline
    json_no_newline
    json_empty_row
    json_incomplete_with_newline
    json_invalid_magic
    json_multi_line
    json_multi_line_error_limit
    json_empty_row_err_limit
    json_6_empty_1_row
    json_bad_rows
    json_wrong_operator_scalar
    json_wrong_operator_array
    json_unicode_row
    json_valid_escapes
    json_invalid_escapes)

if (${GP_MAJOR_VERSION} STRGREATER_EQUAL 6)
    list(APPEND json_regress_TARGETS
        jsonb_with_newline
        jsonb_no_newline
        jsonb_empty_row
        jsonb_incomplete_with_newline
        jsonb_invalid_magic
        jsonb_multi_line
        jsonb_multi_line_error_limit
        jsonb_empty_row_err_limit
        jsonb_6_empty_1_row
        jsonb_bad_rows
        jsonb_wrong_operator_scalar
        jsonb_wrong_operator_array
        jsonb_unicode_row
        jsonb_valid_escapes
        jsonb_invalid_escapes
        jsonb_wrong_column_type)
endif()
set(json_regress_DIR gpfmt_gpss/regress/json_fmt)
RegressTarget_Add(installcheck_json_fmt
    REGRESS ${json_regress_TARGETS}
    INIT_FILE ${json_regress_DIR}/init_file
    DATA_DIR ${json_regress_DIR}/data
    INPUT_DIR ${json_regress_DIR}/input
    OUTPUT_DIR ${json_regress_DIR}/output${GP_MAJOR_VERSION})
add_dependencies(installcheck installcheck_json_fmt)

# kafka_fmt
list(APPEND kafka_regress_TARGETS
    dummy)
if (${GP_MAJOR_VERSION} STRGREATER_EQUAL 6)
    list(APPEND kafka_regress_TARGETS
        kafka_key_jsonb
        kafka_key_jsonb_value_delimited
        kafka_value_jsonb
        kafka_key_jsonb_value_binary
        kafka_key_value_jsonb)
endif()
set(kafka_regress_DIR gpfmt_gpss/regress/kafka_fmt)
RegressTarget_Add(installcheck_kafka_fmt
    REGRESS ${kafka_regress_TARGETS}
    INIT_FILE ${kafka_regress_DIR}/init_file
    SCHEDULE_FILE ${kafka_regress_DIR}/regress_schedule
    DATA_DIR ${kafka_regress_DIR}/data
    INPUT_DIR ${kafka_regress_DIR}/input
    OUTPUT_DIR ${kafka_regress_DIR}/output${GP_MAJOR_VERSION})
add_dependencies(installcheck installcheck_kafka_fmt)

# text_fmt
list(APPEND text_regress_TARGETS
    setup
    text_one_column_normal
    gpdb5_missing_field1
    gpdb5_missing_field2
    gpdb5_mpp12839
    gpdb5_nation
    gpdb5_region
    test_bad_200
    multi_escape_test
    multi_integer_error
    with_null_string
    without_null_string
    with_options_test
    large_row_data
    longlong_column
    test_slash_point
    test_000_case
    test_doff_eoff
    one_line_without_line_demimiter
    data_with_slash_zero
    test_dataflow_extension
)
set(text_regress_DIR gpfmt_gpss/regress/text_fmt)
RegressTarget_Add(installcheck_text_fmt
    REGRESS ${text_regress_TARGETS}
    INIT_FILE ${text_regress_DIR}/init_file
    DATA_DIR ${text_regress_DIR}/data
    INPUT_DIR ${text_regress_DIR}/input
    OUTPUT_DIR ${text_regress_DIR}/output${GP_MAJOR_VERSION})
add_dependencies(installcheck installcheck_text_fmt)

# types regress
if (${GP_MAJOR_VERSION} STRGREATER_EQUAL 6)
    list(APPEND gp_json_regress_TARGETS
        setup
        gp_jsonb
        gp_jsonb_encoding
        gp_jsonb_unsupport
        gp_json_gpdb6
        gp_json_encoding
        gp_json_unsupport)
elseif (${GP_MAJOR_VERSION} EQUAL 5)
    list(APPEND gp_json_regress_TARGETS
        setup
        gp_json_gpdb5
        gp_json_encoding
        gp_json_unsupport)
else()
    list(APPEND gp_json_regress_TARGETS
        dummy)
endif()
set(types_regress_DIR gpfmt_gpss/regress/types)
RegressTarget_Add(installcheck_gptype_gpss
    REGRESS ${gp_json_regress_TARGETS}
    INIT_FILE ${types_regress_DIR}/init_file
    DATA_DIR ${types_regress_DIR}/data
    INPUT_DIR ${types_regress_DIR}/input
    OUTPUT_DIR ${types_regress_DIR}/output${GP_MAJOR_VERSION})
add_dependencies(installcheck installcheck_gptype_gpss)

# greenplum_fdw
if (NOT ${GP_MAJOR_VERSION} EQUAL 5)
    if (NOT FDW_REGRESS_DISABLE)
        list(APPEND greenplum_fdw_regress_TARGETS
            postgres_fdw
            gp_postgres_fdw
            gp2gp
        )
    endif()
    set(greenplum_fdw_DIR greenplum_fdw_${GP_MAJOR_VERSION})
    RegressTarget_Add(installcheck_greenplum_fdw
        REGRESS ${greenplum_fdw_regress_TARGETS}
        INIT_FILE ${greenplum_fdw_DIR}/init_file
        INPUT_DIR ${greenplum_fdw_DIR}/input
        OUTPUT_DIR ${greenplum_fdw_DIR}/output${GP_MAJOR_VERSION})
    add_dependencies(installcheck installcheck_greenplum_fdw)
endif()

# greenplum_fdw across version
if (NOT ${GP_MAJOR_VERSION} EQUAL 5)
    if (NOT FDW_REGRESS_DISABLE)
        if (${GP_MAJOR_VERSION} EQUAL 6)
            list(APPEND greenplum_fdw_across_version_regress_TARGETS
                gp2gp_6_7
            )
        endif()

        if (${GP_MAJOR_VERSION} EQUAL 7)
            list(APPEND greenplum_fdw_across_version_regress_TARGETS
                gp2gp_7_6
            )
        endif()
    endif()
    set(greenplum_fdw_DIR greenplum_fdw_${GP_MAJOR_VERSION})
    RegressTarget_Add(installcheck_greenplum_fdw_across_version
        REGRESS ${greenplum_fdw_across_version_regress_TARGETS}
        INIT_FILE ${greenplum_fdw_DIR}/init_file
        INPUT_DIR ${greenplum_fdw_DIR}/input
        OUTPUT_DIR ${greenplum_fdw_DIR}/output${GP_MAJOR_VERSION})
endif()
