# CMake module for create regress test target.
#
# Usage:
# RegressTarget_Add(<name>
#   REGRESS <test1> <test2> ...
#   INPUT_DIR <input_dir>
#   OUTPUT_DIR <output_dir>
#   [INIT_FILE <init_file>]
#   [SCHEDULE_FILE <schedule_file>]
#   [REGRESS_OPTS <opt1> <opt2> ...]
# )
# All the file path can be the relative path to ${CMAKE_CURRENT_SOURCE_DIR}.
#
# Example:
# RegressTarget_Add(installcheck_avro_fmt
#    REGRESS ${avro_regress_TARGETS}
#    INIT_FILE init_file
#    DATA_DIR data
#    INPUT_DIR input
#    OUTPUT_DIR output${GP_MAJOR_VERSION})
function(RegressTarget_Add name)
    cmake_parse_arguments(
        arg
        ""
        "INPUT_DIR;OUTPUT_DIR;DATA_DIR;INIT_FILE;SCHEDULE_FILE"
        "REGRESS;REGRESS_OPTS"
        ${ARGN})
    if (NOT EXISTS ${PG_PGXS})
        message(FATAL_ERROR
            "Cannot find pg extention makefile. Is 'pg_config' in the $PATH?")
    endif()
    if (NOT arg_OUTPUT_DIR)
        message(FATAL_ERROR
            "'OUTPUT_DIR' needs to be specified.")
    endif()
    if (NOT arg_INPUT_DIR)
        message(FATAL_ERROR
            "'INPUT_DIR' needs to be specified.")
    endif()

    # Set REGRESS test cases
    set(regress_arg REGRESS=\")
    foreach(r IN LISTS arg_REGRESS)
        set(regress_arg ${regress_arg} ${r})
    endforeach()
    set(regress_arg ${regress_arg}\")

    # Set REGRESS options
    if (arg_INIT_FILE)
        get_filename_component(init_file_PATH ${arg_INIT_FILE} ABSOLUTE)
        list(APPEND arg_REGRESS_OPTS "--init=${init_file_PATH}")
    endif()
    if (arg_SCHEDULE_FILE)
        get_filename_component(schedule_file_PATH ${arg_SCHEDULE_FILE} ABSOLUTE)
        list(APPEND arg_REGRESS_OPTS "--schedule=${schedule_file_PATH}")
    endif()
    set(regress_opts_arg REGRESS_OPTS=\")
    foreach(o IN LISTS arg_REGRESS_OPTS)
        set(regress_opts_arg ${regress_opts_arg} ${o})
    endforeach()
    set(regress_opts_arg ${regress_opts_arg}\")

    set(working_DIR "${CMAKE_CURRENT_BINARY_DIR}/regress_${name}")
    file(MAKE_DIRECTORY ${working_DIR})

    get_filename_component(input_DIR ${arg_INPUT_DIR} ABSOLUTE)
    get_filename_component(output_DIR ${arg_OUTPUT_DIR} ABSOLUTE)
    if (arg_DATA_DIR)
        get_filename_component(data_DIR ${arg_DATA_DIR} ABSOLUTE)
        set(ln_data_dir_CMD ln -s ${data_DIR} data)
    endif()

    # VPATH has to be set. PGXS makefile needs it to identify inputdir
    add_custom_target(
        ${name}
        WORKING_DIRECTORY ${working_DIR}
        COMMAND rm -f input
        COMMAND ln -s ${input_DIR} input
        COMMAND rm -f output
        COMMAND ln -s ${output_DIR} output
        COMMAND rm -f data
        COMMAND ${ln_data_dir_CMD}
        COMMAND make -f ${PG_PGXS} VPATH=./ PG_CONFIG=${PG_CONFIG} PGXS=${PG_PGXS} ${regress_arg} ${regress_opts_arg} installcheck)
endfunction()

