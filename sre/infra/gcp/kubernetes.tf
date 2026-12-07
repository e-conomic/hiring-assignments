data "google_client_config" "current" {}

provider "helm" {
  kubernetes = {
    host                   = "https://${google_container_cluster.main.endpoint}"
    token                  = data.google_client_config.current.access_token
    cluster_ca_certificate = base64decode(google_container_cluster.main.master_auth[0].cluster_ca_certificate)
  }
}

locals {
  image_registry = "${var.region}-docker.pkg.dev/${var.project_id}/${google_artifact_registry_repository.images.repository_id}"
}

# Prometheus and Grafana.
resource "helm_release" "monitoring" {
  name             = "kube-prometheus-stack"
  repository       = "https://prometheus-community.github.io/helm-charts"
  chart            = "kube-prometheus-stack"
  version          = "93.6.0"
  namespace        = "monitoring"
  create_namespace = true
  timeout          = 900

  values = [yamlencode({
    alertmanager = { enabled = false }
    grafana      = { sidecar = { dashboards = { searchNamespace = "ALL" } } }
    prometheus   = { prometheusSpec = { serviceMonitorSelectorNilUsesHelmValues = false } }
  })]
}

# document-service and the dummy, from our Helm chart.
resource "helm_release" "document_service" {
  name             = "document-service"
  chart            = "${path.module}/../../deploy/helm/document-service"
  namespace        = "documents"
  create_namespace = true

  values = [yamlencode({
    gateway = { image = { repository = "${local.image_registry}/document-service", tag = var.image_tag } }
    dummy   = { image = { repository = "${local.image_registry}/dummy-pdf-or-png", tag = var.image_tag } }
  })]

  depends_on = [helm_release.monitoring]
}
