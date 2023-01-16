set(HEADERS
  timestamp9.h)

set(SOURCES
  timestamp9.c)

add_library(${PROJECT_NAME} MODULE ${SOURCES} ${HEADERS})

set(VERSIONED_SQL_FILE
    ${PROJECT_NAME}--${TIMESTAMP9_MAJOR_VERSION}.${TIMESTAMP9_MINOR_VERSION}.${TIMESTAMP9_PATCH_VERSION}.sql)
add_custom_command(
  OUTPUT  ${CMAKE_CURRENT_BINARY_DIR}/${VERSIONED_SQL_FILE}
  COMMAND cp ${CMAKE_CURRENT_SOURCE_DIR}/${PROJECT_NAME}.sql ${CMAKE_CURRENT_BINARY_DIR}/${VERSIONED_SQL_FILE}
  DEPENDS ${PROJECT_NAME}.sql
)
add_custom_target(sqlfiles ALL DEPENDS ${CMAKE_CURRENT_BINARY_DIR}/${VERSIONED_SQL_FILE})

# Function to concatenate all files in SRC_FILE_LIST into file OUTPUT_FILE
function(cat_files SRC_FILE_LIST OUTPUT_FILE)
  if (WIN32)
	# Make list of files into string of files separated by "+"
	# to make Windows copy concatenate them

	file(TO_NATIVE_PATH "${SRC_FILE_LIST}" SRC_FILE_LIST_NATIVE)
	string(REPLACE ";" ";+" SQL_LIST_JOINED "${SRC_FILE_LIST_NATIVE}")

	file(TO_NATIVE_PATH "${OUTPUT_FILE}" OUTPUT_FILE_NATIVE)

	set(CAT_CMD copy /B /y ${SQL_LIST_JOINED} "\"${OUTPUT_FILE_NATIVE}\"" >NUL)
  else ()
	set(CAT_CMD cat ${SRC_FILE_LIST} > ${OUTPUT_FILE})
  endif ()
  add_custom_command(
	OUTPUT ${OUTPUT_FILE}
	DEPENDS ${SRC_FILE_LIST}
	WORKING_DIRECTORY ${CMAKE_CURRENT_SOURCE_DIR}
	COMMAND ${CAT_CMD}
	COMMENT "Generating ${OUTPUT_FILE}"
  )
endfunction()


set(INSTALL_FILE ${PROJECT_NAME}--${PROJECT_VERSION_MOD}.sql)
cat_files("timestamp9.sql" ${CMAKE_CURRENT_BINARY_DIR}/${INSTALL_FILE})
add_custom_target(sqlfile ALL DEPENDS ${CMAKE_CURRENT_BINARY_DIR}/${INSTALL_FILE})

set(MOD_FILES
	timestamp9--0.1.0--0.2.0.sql
	timestamp9--0.2.0--0.3.0.sql
	timestamp9--0.3.0--1.0.0.sql
	timestamp9--1.0.0--1.0.1.sql
	timestamp9--1.0.1--1.1.0.sql
	timestamp9--1.1.0--1.2.0.sql
		)

add_custom_target(sqlupdatescripts ALL DEPENDS ${MOD_FILES})

install(
  TARGETS ${PROJECT_NAME}
  DESTINATION ${PG_PKGLIBDIR})

install(
  FILES ${CMAKE_CURRENT_BINARY_DIR}/${INSTALL_FILE}
		${MOD_FILES}
  DESTINATION "${PG_SHAREDIR}/extension")
