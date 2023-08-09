#!/bin/bash
set -euo pipefail

# The function fetch a file which contains the whole terraform cluster information for S3,
# including the IP addresses of all generated hosts, the generated ssh keys and so on.
download_tfstate_file_and_terraform() {
    local s3_bucket_name=$1 s3_bucket_path=$2 tfstate_file=${3}.tfstate terraform_version

    if [[ ! -f $tfstate_file ]]; then
        # It might worth doing some path validation here.
        aws s3 cp "s3://${s3_bucket_name}/${s3_bucket_path}$tfstate_file" .
    fi

    terraform_version=$(jq -r .terraform_version "$tfstate_file")

    wget "https://releases.hashicorp.com/terraform/${terraform_version}/terraform_${terraform_version}_linux_amd64.zip"
    unzip "terraform_${terraform_version}_linux_amd64.zip" -d ~/
    chmod +x ~/terraform
}

CLUSTER_NAME=$(< terraform*/name)

download_tfstate_file_and_terraform "$BUCKET_NAME" "$BUCKET_PATH" "$CLUSTER_NAME"