# Regress tests
list(APPEND customfmt_regress_TARGETS
    setup
    key_value
    key_only
    value_only
)

RegressTarget_Add(installcheck_custom_fmt
    REGRESS ${customfmt_regress_TARGETS}
    INIT_FILE init_file
    DATA_DIR data
    INPUT_DIR input
    OUTPUT_DIR output${GP_MAJOR_VERSION})
add_dependencies(installcheck installcheck_custom_fmt)
