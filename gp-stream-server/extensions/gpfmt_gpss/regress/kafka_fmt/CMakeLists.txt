# Regress tests
list(APPEND kafka_regress_TARGETS
    dummy)
if ((${GP_MAJOR_VERSION} EQUAL 6) OR
    (${GP_MAJOR_VERSION} EQUAL 7))
    list(APPEND kafka_regress_TARGETS
        kafka_key_jsonb
        kafka_key_jsonb_value_delimited
        kafka_value_jsonb
        kafka_key_jsonb_value_binary
        kafka_key_value_jsonb)
endif()

RegressTarget_Add(installcheck_kafka_fmt
    REGRESS ${kafka_regress_TARGETS}
    INIT_FILE init_file
    SCHEDULE_FILE regress_schedule
    DATA_DIR data
    INPUT_DIR input
    OUTPUT_DIR output${GP_MAJOR_VERSION})
add_dependencies(installcheck installcheck_kafka_fmt)
