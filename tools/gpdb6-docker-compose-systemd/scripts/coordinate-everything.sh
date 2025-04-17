#! /bin/bash
set -ex

if [[ -n "${BEHAVE_FLAGS}" ]]; then
  docker exec -it cdw /gpdb-scripts/run_behave_tests.sh "${BEHAVE_FLAGS}"
else
  docker exec -it \
    -e LANG=C.UTF-8 \
    -e LC_CTYPE=C.UTF-8 \
    -e LC_NUMERIC=C.UTF-8 \
    -e LC_TIME=C.UTF-8 \
    -e LC_COLLATE=C.UTF-8 \
    -e utility=${utility} \
    -e package=${package} \
    cdw /gpdb-scripts/run_integration_tests.sh
fi
