output "aws_region" {
  description = "AWS region configured in this stack."
  value       = var.aws_region
}

output "github_actions_role_arn" {
  description = "Set this as the AWS_ROLE_ARN GitHub Actions repository variable."
  value       = aws_iam_role.github_actions.arn
}

output "github_oidc_provider_arn" {
  description = "ARN of the GitHub Actions OIDC identity provider."
  value       = local.github_oidc_provider_arn
}

output "ecr_repositories" {
  description = "ECR repository names, URLs, and ARNs."
  value = {
    for name, repo in aws_ecr_repository.images : name => {
      url = repo.repository_url
      arn = repo.arn
    }
  }
}
