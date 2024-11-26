#!/usr/bin/env bash
#
# NAME
#    pause-jobs - Pause/unpause all jobs in a Concourse pipeline
#
# SYNOPSIS
#    pause-jobs [<options>]
#
# DESCRIPTION
#
#    Pause all jobs in a specific Concourse pipeline.
#
#    -p
#        Name of the pipeline, required
#
#    -t
#        Fly target, defaults to "dev"
#
#    -a
#        Action, can be either "pause" or "unpause", defaults to "pause"
#
#    -e
#        File of newline separated job names to exclude from the "action"
#
#    -f
#        Fly command to use (e.g. fly7.9.1), defaults to "fly"
#
#    -h
#           Output this documentation.
#
# EXAMPLES
#
#    pause-jobs -p my-pipeline
#        Pause/unpause all jobs in the pipeline named "my-pipeline"
#
################################################################################

set -o errexit -o noclobber -o nounset -o pipefail

usage() {
    while IFS= read -r line || [[ -n "$line" ]]
    do
        case "$line" in
            '#!'*) # Shebang line
                ;;
            ''|'##'*|[!#]*) # End of comments
                exit "${1:-0}"
                ;;
            *) # Comment line
                printf '%s\n' "$line" >&2 # Remove comment prefix
                ;;
        esac
    done < "$0"
}

warning() {
    if [[ -t 1 ]]
    then
        tput setf 4 || tput setaf 1
    fi

    printf '%s\n' "$@" >&2

    if [[ -t 1 ]]
    then
       tput sgr0 # Reset formatting
    fi
}

error() {
    printf '%s' "$(basename -- "$0"): " >&2

    if [[ -t 1 ]]
    then
        tput setf 4 || tput setaf 1
    fi

    # If the last parameter is a number, it's not part of the messages
    exit_code=1
    while true
    do
        if [[ $# -eq 0 ]]
        then
            break
        fi
        if [[ $# -eq 1 ]]
        then
            case "$1" in
                ''|*[!0-9]*)
                    ;;
                *)
                    exit_code="$1"
                    shift
                    continue
            esac
        fi
        printf '%s\n' "$1" >&2
        shift
    done

    if [[ -t 1 ]]
    then
       tput sgr0 # Reset formatting
    fi

    exit "$exit_code"
}



if [[ $# -eq 0 ]]; then
    usage
    exit 1
fi


# Parameter defaults
FLY_TARGET="dev"
FLY_ACTION="pause"
FLY_EXCLUDE_LIST=""
FLY_CMD="fly"

OPTS="p:t:a:e:f:h"

while getopts ${OPTS} opt; do
    case ${opt} in
        p) PIPELINE="$OPTARG";;
        t) FLY_TARGET="$OPTARG";;
        a) FLY_ACTION="$OPTARG";;
        e) FLY_EXCLUDE_LIST="$OPTARG";;
        f) FLY_CMD="$OPTARG";;
        h) usage ;;
        *) echo "Invalid option: $1"; exit 1;;
    esac
done

case "$FLY_ACTION" in
    pause) ;;
    unpause) ;;
    resume) FLY_ACTION="unpause" ;; # Alias of "unpause"
    *) echo 'Error: Action may either one of `pause`, `resume` or `unpause`.'; exit 1;;
esac

for j in $(${FLY_CMD} -t ${FLY_TARGET} jobs -p ${PIPELINE} --json | jq -r '.[].name'); do
    if [[ -z ${FLY_EXCLUDE_LIST} ]] || ! grep -Fxq "$j" "${FLY_EXCLUDE_LIST}"; then
        ${FLY_CMD} -t ${FLY_TARGET} ${FLY_ACTION}-job -j ${PIPELINE}/$j
    fi
done
