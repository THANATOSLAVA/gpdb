provider "google" {
  project = "${var.project}"
  region  = "${var.region}"
  zone    = "${var.region_zone}"
}

resource "google_compute_network" "gpdb_net" {
  name                    = "${var.name_prefix}net"
  auto_create_subnetworks = "false"
}

resource "google_compute_firewall" "allow-ssh" {
  name    = "allow-ssh-${google_compute_network.gpdb_net.name}"
  network = "${google_compute_network.gpdb_net.name}"

  allow {
    protocol = "tcp"
    ports    = ["22"]
  }

  allow {
    protocol = "icmp"
  }
}

resource "google_compute_instance" "crossload" {
  name                      = "${var.name_prefix}crossload"
  allow_stopping_for_update = "true"
  machine_type              = "${var.crossload_machine_type}"

  boot_disk {
    initialize_params {
      image = "${var.crossload_disk_image}"
      type  = "${var.crossload_disk_type}"
      size  = "${var.crossload_disk_size}"
    }
  }

  network_interface {
    network = "default"
    access_config {}
  }

  service_account {
    scopes = ["storage-ro"]
  }
}

output "crossloadip" {
  value = "${google_compute_instance.crossload.network_interface.0.access_config.0.nat_ip}"
}