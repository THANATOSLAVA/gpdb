# Generate test data
# TODO: Only generate huge data now. Maybe other data should be generated
#       as well?
add_custom_target(delimiter_datagen
    COMMAND LD_LIBRARY_PATH= go build -o delimiter_datagen generator/write_huge_data/write_huge_data.go
    WORKING_DIRECTORY ${CMAKE_CURRENT_SOURCE_DIR})
add_custom_target(gen_test_data_delimiter
    COMMAND ./delimiter_datagen
    WORKING_DIRECTORY ${CMAKE_CURRENT_SOURCE_DIR}
    COMMENT "Generating delimiter test data"
    DEPENDS delimiter_datagen)
add_dependencies(gen_test_data gen_test_data_delimiter)

# Regress tests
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
    huge_data)

RegressTarget_Add(installcheck_delimiter_fmt
    REGRESS ${delimiter_regress_TARGETS}
    INIT_FILE init_file
    DATA_DIR data
    INPUT_DIR input
    OUTPUT_DIR output${GP_MAJOR_VERSION})
add_dependencies(installcheck installcheck_delimiter_fmt)
