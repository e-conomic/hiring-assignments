output "get_credentials" {
  description = "Run this to use kubectl with the cluster."
  value       = "gcloud container clusters get-credentials ${google_container_cluster.main.name} --zone ${var.zone} --project ${var.project_id}"
}

output "image_registry" {
  value = local.image_registry
}

# Values for the GitHub repository variables used by the workflow.
output "github_workload_identity_provider" {
  value = google_iam_workload_identity_pool_provider.github.name
}

output "github_service_account" {
  value = google_service_account.github.email
}
