include(${CMAKE_SOURCE_DIR}/cmake/Regress.cmake)

RegressTarget_Add(regress
    INIT_FILE
    ${CMAKE_CURRENT_SOURCE_DIR}/init_file
    SQL_DIR ${CMAKE_CURRENT_SOURCE_DIR}/sql
    EXPECTED_DIR ${CMAKE_CURRENT_SOURCE_DIR}/expected
    RESULTS_DIR ${CMAKE_CURRENT_SOURCE_DIR}/results
    DATA_DIR ${CMAKE_CURRENT_SOURCE_DIR}/data
    SCHEDULE_FILE ${CMAKE_CURRENT_SOURCE_DIR}/regress_schedule
    REGRESS_OPTS "--load-extension=timestamp9"
    --dbname=contrib_regression)

add_custom_target(installcheck)
add_dependencies(installcheck regress)
