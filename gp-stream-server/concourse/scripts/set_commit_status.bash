#!/bin/sh

ATC_URL=$(cat meta/atc-external-url)
BUILD_JOB_NAME=$(cat meta/build-job-name)
BUILD_NAME=$(cat meta/build-name)
BUILD_PIPELINE_NAME=$(cat meta/build-pipeline-name)
BUILD_TEAM_NAME=$(cat meta/build-team-name)

URL=${ATC_URL}/teams/${BUILD_TEAM_NAME}/pipelines/${BUILD_PIPELINE_NAME}/jobs/${BUILD_JOB_NAME}/builds/${BUILD_NAME}

cd gpss_src
COMMIT_HASH=$(git rev-parse HEAD)
POST_DATA='{"state":"'${STATUS}'", "target_url":"'${URL}'", "description":"'${STATUS}'", "context":"continuous-integration/concourse"}'
echo $POST_DATA > data.json
curl -d "@data.json" -H "Authorization: token ${API_TOKEN}" https://api.github.com/repos/pivotal/gp-stream-server/statuses/${COMMIT_HASH}
