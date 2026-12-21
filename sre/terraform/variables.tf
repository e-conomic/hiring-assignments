variable "aws_region" {
  description = "AWS region for ECR repositories and IAM resources."
  type        = string
  default     = "eu-west-1"
}

variable "project_name" {
  description = "Project name applied as a default AWS tag."
  type        = string
  default     = "doc-stack"
}

variable "github_owner" {
  description = "GitHub user or organization that owns the repository."
  type        = string
  default     = "darosadev"
}

variable "github_repo" {
  description = "GitHub repository name allowed to assume the publish role."
  type        = string
  default     = "hiring-assignments"
}

variable "github_branch" {
  description = "Branch allowed to assume the publish role when using a branch-scoped subject."
  type        = string
  default     = "master"
}

variable "github_oidc_subject" {
  description = "Optional explicit OIDC sub claim. Leave empty to derive repo:<owner>/<repo>:ref:refs/heads/<branch>."
  type        = string
  default     = ""
}

variable "create_github_oidc_provider" {
  description = "Create the GitHub Actions OIDC identity provider. Set to false if the account already has it."
  type        = bool
  default     = true
}

variable "github_oidc_provider_arn" {
  description = "Existing GitHub OIDC provider ARN when create_github_oidc_provider is false."
  type        = string
  default     = ""
}

variable "github_actions_role_name" {
  description = "Name of the IAM role assumed by GitHub Actions."
  type        = string
  default     = "github-actions-images"
}

variable "ecr_repository_names" {
  description = "ECR repositories to create, one per published image."
  type        = list(string)
  default = [
    "dummy-service",
    "doc-service",
    "doc-prometheus",
    "doc-grafana",
  ]

  validation {
    condition     = length(var.ecr_repository_names) > 0
    error_message = "Provide at least one ECR repository name."
  }
}

variable "ecr_image_tag_mutability" {
  description = "ECR tag mutability. MUTABLE allows the workflow's latest tag to move."
  type        = string
  default     = "MUTABLE"

  validation {
    condition     = contains(["MUTABLE", "IMMUTABLE"], var.ecr_image_tag_mutability)
    error_message = "ecr_image_tag_mutability must be MUTABLE or IMMUTABLE."
  }
}

variable "ecr_untagged_image_retention_days" {
  description = "Days after which untagged images expire."
  type        = number
  default     = 14

  validation {
    condition     = var.ecr_untagged_image_retention_days >= 1
    error_message = "ecr_untagged_image_retention_days must be at least 1."
  }
}
