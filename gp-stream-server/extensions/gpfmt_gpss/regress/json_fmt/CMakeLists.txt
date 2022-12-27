# Regress tests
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

if ((${GP_MAJOR_VERSION} EQUAL 6) OR
    (${GP_MAJOR_VERSION} EQUAL 7))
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
        jsonb_invalid_escapes)
endif()

RegressTarget_Add(installcheck_json_fmt
    REGRESS ${json_regress_TARGETS}
    INIT_FILE init_file
    DATA_DIR data
    INPUT_DIR input
    OUTPUT_DIR output${GP_MAJOR_VERSION})
add_dependencies(installcheck installcheck_json_fmt)
