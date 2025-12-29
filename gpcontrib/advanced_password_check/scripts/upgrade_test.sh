#!/usr/bin/env bash

set -ex

# Function to get the extension version
get_extension_version() {
    version=$(psql -d contrib_regression -t -c "SELECT extversion FROM pg_extension WHERE extname = 'advanced_password_check';")
    echo $version
}

# Function to comment out "test: policy" if version is below 1.4
comment_test_policy() {
    local version=$1
    local schedule_file="./schedule"

    if [[ $version == "1.0" || $version == "1.1" || $version == "1.2" || $version == "1.3" ]]; then
        perl -i.bak -pe 's/^test: policy/# test: policy/' $schedule_file
    fi
}

# Remove previously installed extension.
psql -d contrib_regression -c "drop extension advanced_password_check cascade" || echo "Database is clean."
echo $(psql -d contrib_regression -c "\dx")

# upgrade 1.0 to 1.2
psql -d contrib_regression -c "create extension advanced_password_check version '1.0'"
echo $(psql -d contrib_regression -c "\dx")

psql -d contrib_regression -c "alter extension advanced_password_check update to '1.2'"
echo $(psql -d contrib_regression -c "\dx")

make clean

version=$(get_extension_version)
comment_test_policy $version

UPGRADE_TEST="1" make installcheck installcheck-isolation2

# upgrade 1.1 to 1.2
psql -d contrib_regression -c "create extension advanced_password_check version '1.1'"
echo $(psql -d contrib_regression -c "\dx")

psql -d contrib_regression -c "alter extension advanced_password_check update to '1.2'"
echo $(psql -d contrib_regression -c "\dx")

make clean
version=$(get_extension_version)
comment_test_policy $version

make installcheck installcheck-isolation2

# upgrade 1.2 to 1.3
psql -d contrib_regression -c "create extension advanced_password_check version '1.2'"
echo $(psql -d contrib_regression -c "\dx")

psql -d contrib_regression -c "alter extension advanced_password_check update to '1.3'"
echo $(psql -d contrib_regression -c "\dx")

make clean
version=$(get_extension_version)
comment_test_policy $version

make installcheck installcheck-isolation2

# upgrade 1.3 to 1.4
psql -d contrib_regression -c "create extension advanced_password_check version '1.3'"
echo $(psql -d contrib_regression -c "\dx")

psql -d contrib_regression -c "alter extension advanced_password_check update to '1.4'"
echo $(psql -d contrib_regression -c "\dx")

make clean
version=$(get_extension_version)
comment_test_policy $version

make installcheck installcheck-isolation2
