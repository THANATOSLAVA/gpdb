add_custom_target(text_datagen
    COMMAND LD_LIBRARY_PATH= go build -o text_datagen generator/large_row_data/large_row_data.go
    WORKING_DIRECTORY ${CMAKE_CURRENT_SOURCE_DIR})
add_custom_target(gen_test_data_text
    COMMAND ./text_datagen
    WORKING_DIRECTORY ${CMAKE_CURRENT_SOURCE_DIR}
    COMMENT "Generating text test data"
    DEPENDS text_datagen)
add_dependencies(gen_test_data gen_test_data_text)
# Regress tests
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
    test_dataflow_extension
)

RegressTarget_Add(installcheck_text_fmt
    REGRESS ${text_regress_TARGETS}
    INIT_FILE init_file
    DATA_DIR data
    INPUT_DIR input
    OUTPUT_DIR output${GP_MAJOR_VERSION})
add_dependencies(installcheck installcheck_text_fmt)
