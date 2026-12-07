output "get_credentials" {
  description = "Run this to use kubectl with the cluster."
  value       = "gcloud container clusters get-credentials ${google_container_cluster.main.name} --zone ${var.zone} --project ${var.project_id}"
}

output "image_registry" {
  value = local.image_registry
}
