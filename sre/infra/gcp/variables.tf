variable "project_id" {
  description = "GCP project to deploy into."
  type        = string
}

variable "region" {
  description = "Region for the image registry."
  type        = string
  default     = "europe-west1"
}

variable "zone" {
  description = "Zone for the cluster."
  type        = string
  default     = "europe-west1-b"
}

variable "image_tag" {
  description = "Tag of the images in Artifact Registry (the git commit)."
  type        = string
}
