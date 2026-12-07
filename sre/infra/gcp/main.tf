provider "google" {
  project = var.project_id
  region  = var.region
}

# Turn on the Google Cloud APIs we use.
resource "google_project_service" "apis" {
  for_each = toset([
    "compute.googleapis.com",
    "container.googleapis.com",
    "artifactregistry.googleapis.com",
    # Used by the GitHub Actions login (github.tf).
    "iam.googleapis.com",
    "iamcredentials.googleapis.com",
    "sts.googleapis.com",
  ])

  service            = each.value
  disable_on_destroy = false
}

# Network for the cluster. Auto mode creates one subnet per region.
resource "google_compute_network" "main" {
  name                    = "document-service"
  auto_create_subnetworks = true

  depends_on = [google_project_service.apis]
}

resource "google_artifact_registry_repository" "images" {
  repository_id = "documents"
  location      = var.region
  format        = "DOCKER"

  depends_on = [google_project_service.apis]
}

resource "google_container_cluster" "main" {
  name       = "document-service"
  location   = var.zone # zonal: cheaper than a regional cluster
  network    = google_compute_network.main.name
  subnetwork = google_compute_network.main.name

  initial_node_count = 2
  node_config {
    machine_type = "e2-standard-2"
    disk_size_gb = 30
  }

  # Allows `terraform destroy` to delete the cluster.
  deletion_protection = false

  depends_on = [google_project_service.apis]
}
