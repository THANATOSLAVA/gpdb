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
#    -p, --pipeline
#        Name of the pipeline, required
#
#    -t, --target
#        Fly target, defaults to "dev"
#
#    -a, --action
#        Action, can be either "pause" or "unpause", defaults to "pause"
#
#    -e, --exclude-file
#        File of newline separated job names to exclude from the "action"
#
#    -h, --help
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

OPTS=$(getopt -n pause-jobs -o p:t:a:e:h -l pipeline:,target:,action:,exclude-file:,help -- "$@")
if [ $? != 0 ] ; then echo "Terminating..." >&2 ; exit 1 ; fi
eval set -- "$OPTS"

while true; do
    case "$1" in
        -p|--pipeline) PIPELINE="$2"; shift 2 ;;
        -t|--target) FLY_TARGET="$2"; shift 2 ;;
        -a|--action) FLY_ACTION="$2"; shift 2 ;;
        -e|--exclude-file) FLY_EXCLUDE_LIST="$2"; shift 2 ;;

        -h|--help) usage ;;
        --) shift; break ;;
        *) echo "Error: $1"; exit 1;;
    esac
done

case "$FLY_ACTION" in
    pause) ;;
    unpause) ;;
    resume) FLY_ACTION="unpause" ;; # Alias of "unpause"
    *) echo 'Error: Action may either one of `pause`, `resume` or `unpause`.'; exit 1;;
esac

for j in $(fly -t ${FLY_TARGET} jobs -p ${PIPELINE} --json | jq -r '.[].name'); do
    if [[ -z ${FLY_EXCLUDE_LIST} ]] || ! grep -Fxq "$j" "${FLY_EXCLUDE_LIST}"; then
        fly -t ${FLY_TARGET} ${FLY_ACTION}-job -j ${PIPELINE}/$j
    fi
done
