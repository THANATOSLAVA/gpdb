provider "google" {
  project = "${var.project}"
  region  = "${var.region}"
  zone    = "${var.region_zone}"
}

module "network" {
  source      = "./network"
  name_prefix = "gpss-"

  region      = "${var.region}"
  region_zone = "${var.region_zone}"
}

module "kafka" {
  source             = "./kafka"
  name_prefix        = "gpss-"
  subnet_name        = "${module.network.subnet_name}"
  kafka_machine_type = "${var.kafka_machine_type}"
}

module "etl" {
  source           = "./etl"
  name_prefix      = "gpss-"
  subnet_name      = "${module.network.subnet_name}"
  etl_machine_type = "${var.etl_machine_type}"
}

module "gpdb" {
  source               = "./gpdb"
  name_prefix          = "gpss-"
  subnet_name          = "${module.network.subnet_name}"
  segment_hosts        = "${var.segment_hosts}"
  segment_machine_type = "${var.segment_machine_type}"
}

output "mdwip" {
  value = "${module.gpdb.mdw-ip}"
}

output "etlip" {
  value = "${module.etl.etl-ip}"
}
output "kafkaip" {
  value = "${module.kafka.kafka-ip}"
}
output "prefix" {
  value = "gpss"
}
output "cluster_host_list" {
  value = "${module.gpdb.sdw-host-list}"
}