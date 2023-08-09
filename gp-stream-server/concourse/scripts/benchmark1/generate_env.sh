#!/bin/bash

# The function parses the terraform configuration file, to get the private ssh keys which
# are the ssh credentials to access the hosts.
generate_env_files(){

    local CLUSTER_NAME=$1
    local ENV_FILES_DIR=${CLUSTER_NAME}_env_files
    mkdir $ENV_FILES_DIR
    local TFSTATE_FILE=${CLUSTER_NAME}.tfstate

    local gpdb_private_key_pem
    local etl_private_key_pem

    local kafka_private_key_pem
    etl_private_key_pem=$(jq -r '.modules[1].outputs.custom_ssh_key_values.value.private_key_pem' "$TFSTATE_FILE")
    if [[ $etl_private_key_pem == null || -z $etl_private_key_pem ]]; then
        etl_private_key_pem=$(jq -r '.modules[1].resources."tls_private_key.keypair_gen".primary.attributes.private_key_pem' "$TFSTATE_FILE")
    fi
    echo "$etl_private_key_pem" > "${ENV_FILES_DIR}/etl_private_key.pem"
    chmod 600 "${ENV_FILES_DIR}/etl_private_key.pem"

    gpdb_private_key_pem=$(jq -r '.modules[2].outputs.custom_ssh_key_values.value.private_key_pem' "$TFSTATE_FILE")
    if [[ $gpdb_private_key_pem == null || -z $gpdb_private_key_pem ]]; then
        gpdb_private_key_pem=$(jq -r '.modules[2].resources."tls_private_key.keypair_gen".primary.attributes.private_key_pem' "$TFSTATE_FILE")
    fi
    echo "$gpdb_private_key_pem" > "${ENV_FILES_DIR}/gpdb_private_key.pem"
    chmod 600 "${ENV_FILES_DIR}/gpdb_private_key.pem"


    kafka_private_key_pem=$(jq -r '.modules[3].outputs.custom_ssh_key_values.value.private_key_pem' "$TFSTATE_FILE")
    if [[ $kafka_private_key_pem == null || -z $kafka_private_key_pem ]]; then
        kafka_private_key_pem=$(jq -r '.modules[3].resources."tls_private_key.keypair_gen".primary.attributes.private_key_pem' "$TFSTATE_FILE")
    fi
    echo "$kafka_private_key_pem" > "${ENV_FILES_DIR}/kafka_private_key.pem"
    chmod 600 "${ENV_FILES_DIR}/kafka_private_key.pem"

# Add the ssh-key of 'run_test' host to the '~/.ssh/authorized_keys' file. And we can access
# the hosts without additional credentials.
    scp -i $ENV_FILES_DIR/kafka_private_key.pem ~/.ssh/id_rsa.pub gpadmin@$KAFKA_IP:~/.ssh/
ssh -i $ENV_FILES_DIR/kafka_private_key.pem -T gpadmin@$KAFKA_IP <<-EOF
    cat ~/.ssh/id_rsa.pub >> ~/.ssh/authorized_keys
    rm -rf ~/.ssh/id_rsa.pub
EOF
    scp -i $ENV_FILES_DIR/etl_private_key.pem ~/.ssh/id_rsa.pub gpadmin@$ETL_IP:~/.ssh/
ssh -i $ENV_FILES_DIR/etl_private_key.pem -T gpadmin@$ETL_IP <<-EOF
    cat ~/.ssh/id_rsa.pub >> ~/.ssh/authorized_keys
    rm -rf ~/.ssh/id_rsa.pub
EOF

    scp -i $ENV_FILES_DIR/gpdb_private_key.pem ~/.ssh/id_rsa.pub ~/.ssh/id_rsa ${ENV_FILES_DIR}/gpdb_private_key.pem gpadmin@$MDW_IP:~/.ssh/
ssh -i $ENV_FILES_DIR/gpdb_private_key.pem -T gpadmin@$MDW_IP <<-EOF
    cat ~/.ssh/id_rsa.pub >> ~/.ssh/authorized_keys
EOF
}

config_sdws () {
    echo "Loop starts, NUMBER_OF_NODES = ${NUMBER_OF_NODES}"
    for((id=0; id < NUMBER_OF_NODES; ++id)); do
      echo "gpadmin@$PREFIX-sdw$id begin."
      ssh -T gpadmin@$MDW_IP <<-EOF
       scp -o StrictHostKeyChecking=no -i ~/.ssh/gpdb_private_key.pem ~/.ssh/id_rsa.pub ~/.ssh/id_rsa "gpadmin@$PREFIX-sdw$id":~/.ssh/
       ssh -i ~/.ssh/gpdb_private_key.pem "gpadmin@$PREFIX-sdw$id" "cat ~/.ssh/id_rsa.pub >> ~/.ssh/authorized_keys"
       ssh -i ~/.ssh/gpdb_private_key.pem "gpadmin@$PREFIX-sdw$id" "sudo update-crypto-policies --set default"
       ssh -i ~/.ssh/gpdb_private_key.pem "gpadmin@$PREFIX-sdw$id" "sudo systemctl stop firewalld"
EOF
    done
}

CLUSTER_NAME=$(< terraform*/name)
generate_env_files "$CLUSTER_NAME"
config_sdws