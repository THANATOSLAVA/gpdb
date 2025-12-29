#!/usr/bin/env bash

set -ex

psql -d contrib_regression -c "drop extension advanced_password_check cascade" || echo "advanced_password_check is not installed"
echo $(psql -d contrib_regression -c "\dx")

gpconfig -c shared_preload_libraries -v ""
gpstop -arf
