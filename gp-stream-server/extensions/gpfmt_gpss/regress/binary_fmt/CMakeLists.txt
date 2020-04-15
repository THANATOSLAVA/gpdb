# Regress tests
list(APPEND binary_regress_TARGETS
    setup
    valid_data
    invalid_magic
    not_bytea_column
    zero_length_data
    error_rows)

RegressTarget_Add(installcheck_binary_fmt
    REGRESS ${binary_regress_TARGETS}
    INIT_FILE init_file
    DATA_DIR data
    INPUT_DIR input
    OUTPUT_DIR output${GP_MAJOR_VERSION})
add_dependencies(installcheck installcheck_binary_fmt)
