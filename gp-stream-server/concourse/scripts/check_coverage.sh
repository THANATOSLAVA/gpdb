#!/bin/bash
# Compare the coverage reports with the given coverage threshold.
# Exit with error if the coverage rate is not high enough.
# Example which needs to run from the root directory of the project:
# ./concourse/scripts/check_coverage.sh /tmp/gpss_cov .cov_threshold
# To generate the threshold based on current coverage:
# ./concourse/scripts/check_coverage.sh /tmp/gpss_cov .cov_threshold 1
set -e

REPORTS_DIR=$1
THRESHOLD_FILE=$2
GENERATE_THRESHOD=$3
# If the threshold cannot be found, use the default.
DEFAULT_THRESHOLD=80.0
TOTAL_COV_RE='total.*\(statements\)[[:blank:]]*(.*)\%'

check_failed=false

# Delete the threshold file before generating
if [ ! -z ${GENERATE_THRESHOD} ]; then
    rm -f $THRESHOLD_FILE
fi
# Check if the threshold file exist
if [ -z ${GENERATE_THRESHOD} ] && [ ! -f "${THRESHOLD_FILE}" ]; then
    >&2 echo "The threshold file '${THRESHOLD_FILE}' doesn't exist."
    exit 1
fi

# Iterate the packages in coverage report
while read cov_file; do
    # Trim the base dir and cov file name
    package=${cov_file#"${REPORTS_DIR}/"}
    package=${package%"/coverage.out"}
    echo -n "The current coverage rate of '$package': "

    # Get function and overall coverage
    cov_all=$(go tool cover -func="${cov_file}")
    # Filter out the overall coverage
    if [[ ${cov_all} =~ ${TOTAL_COV_RE} ]]; then
        cov_rate="${BASH_REMATCH[1]}"
        echo ${cov_rate}
    else
        >&2 echo "The overall coverage rate cannot be found for '${package}'."
        exit 1
    fi

    if [ -z ${GENERATE_THRESHOD} ]; then
        # Check the coverage rate against the threshold file
        threshold=$(cat "${THRESHOLD_FILE}" | grep "^${package}:" | cut -f2 -d':')
        if [ -z ${threshold} ]; then
            threshold=${DEFAULT_THRESHOLD}
        fi
        # Remove the fixed point so we can compare in bash
        r=${cov_rate/\.}
        t=${threshold/\.}
        if (( t > r )); then
            check_failed=true
            >&2 echo "Coverage rate is too low for package '${package}'. ${cov_rate}% vs ${threshold}%."
        fi
    else
        # Create threshold file
        echo "${package}:${cov_rate}" >> ${THRESHOLD_FILE}
    fi
done <<< "$(find "${REPORTS_DIR}" -name 'coverage.out')"

if [ ! -z ${GENERATE_THRESHOD} ]; then
    echo "Coverage threshold file '${THRESHOLD_FILE}' has been generated."
    exit 0
fi

if  [ "${check_failed}" = true ]; then
    >&2 echo "Coverage check failed."
    exit 1
else
    echo "Coverage check passed."
fi
