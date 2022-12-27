# Regress tests
list(APPEND gp_json_regress_TARGETS
    gp_jsonb_setup
    gp_jsonb
    gp_jsonb_encoding_preserve_ill_off
    gp_jsonb_encoding_preserve_ill_on
    gp_jsonb_unsupport
)

if (NOT ${GP_MAJOR_VERSION} EQUAL 5)
RegressTarget_Add(installcheck_gptype_gpss
    REGRESS ${gp_json_regress_TARGETS}
    INIT_FILE init_file
    DATA_DIR data
    INPUT_DIR input
    OUTPUT_DIR output${GP_MAJOR_VERSION})
else()
add_custom_target(installcheck_gptype_gpss
    COMMAND
    ${CMAKE_COMMAND} -E echo "gptype_gpss is not supported on gpdb${GP_MAJOR_VERSION} yet.")
endif()
add_dependencies(installcheck installcheck_gptype_gpss)
