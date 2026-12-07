# Lets GitHub Actions log in to GCP without a stored key (Workload Identity Federation).
# GitHub proves "I am a workflow from var.github_repository", and Google lets it act as
# the github-deployer service account, which can only push images and deploy to GKE.

resource "google_service_account" "github" {
  account_id   = "github-deployer"
  display_name = "GitHub Actions deployer"
}

resource "google_project_iam_member" "github" {
  for_each = toset([
    "roles/artifactregistry.writer", # push images
    "roles/container.developer",     # deploy to the cluster with Helm
  ])

  project = var.project_id
  role    = each.value
  member  = "serviceAccount:${google_service_account.github.email}"
}

resource "google_iam_workload_identity_pool" "github" {
  workload_identity_pool_id = "github"

  depends_on = [google_project_service.apis]
}

resource "google_iam_workload_identity_pool_provider" "github" {
  workload_identity_pool_id          = google_iam_workload_identity_pool.github.workload_identity_pool_id
  workload_identity_pool_provider_id = "github"

  oidc {
    issuer_uri = "https://token.actions.githubusercontent.com"
  }
  attribute_mapping = {
    "google.subject"       = "assertion.sub"
    "attribute.repository" = "assertion.repository"
  }
  # Only workflows from this repository can log in.
  attribute_condition = "assertion.repository == \"${var.github_repository}\""
}

resource "google_service_account_iam_member" "github" {
  service_account_id = google_service_account.github.name
  role               = "roles/iam.workloadIdentityUser"
  member             = "principalSet://iam.googleapis.com/${google_iam_workload_identity_pool.github.name}/attribute.repository/${var.github_repository}"
}
