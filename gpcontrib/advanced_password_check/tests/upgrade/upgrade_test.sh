#!/usr/bin/env bash

set -ex

# upgrade 1.0 to 1.2
psql -d contrib_regression -c "create extension advanced_password_check version '1.0'"
echo $(psql -d contrib_regression -c "\dx")

psql -d contrib_regression -c "alter extension advanced_password_check update to '1.2'"
echo $(psql -d contrib_regression -c "\dx")

make clean
make -C tests create_expected
UPGRADE_TEST="1" make -C tests installcheck-regress
make -C tests installcheck-isolation2

# upgrade 1.1 to 1.2
psql -d contrib_regression -c "create extension advanced_password_check version '1.1'"
echo $(psql -d contrib_regression -c "\dx")

psql -d contrib_regression -c "alter extension advanced_password_check update to '1.2'"
echo $(psql -d contrib_regression -c "\dx")

make clean
make -C tests create_expected
make -C tests installcheck-regress
make -C tests installcheck-isolation2

# upgrade 1.2 to 1.3
psql -d contrib_regression -c "create extension advanced_password_check version '1.2'"
echo $(psql -d contrib_regression -c "\dx")

psql -d contrib_regression -c "alter extension advanced_password_check update to '1.3'"
echo $(psql -d contrib_regression -c "\dx")

make clean
make -C tests create_expected
make -C tests installcheck-regress
make -C tests installcheck-isolation2
