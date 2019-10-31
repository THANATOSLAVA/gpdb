resource "google_compute_instance" "segments" {
  count        = "${var.segment_hosts}"
  name         = "${var.name_prefix}sdw${count.index}"
  machine_type = "${var.segment_machine_type}"

  boot_disk {
    initialize_params {
      image = "${var.segment_disk_image}"
      type  = "${var.segment_disk_type}"
      size  = "${var.segment_disk_size}"
    }
  }

  scratch_disk {
      interface = "NVME"
  }
  network_interface {
    subnetwork = "${var.subnet_name}"
  }
}
