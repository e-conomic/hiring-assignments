# Terraform: registry and GitHub Actions authentication

This Terraform stack provisions the AWS resources required by the container image pipeline:

- Four Amazon ECR repositories: `dummy-service`, `doc-service`, `doc-prometheus`, `doc-grafana`
- Push-on-push image scanning and a lifecycle rule for untagged images
- The GitHub Actions OIDC identity provider (unless one already exists)
- An IAM role scoped to this repository and branch with permission to push to those repositories

The EKS cluster and networking will be added to Terraform later. Kubernetes workloads remain managed by the Helm chart in [`../charts/doc-stack`](../charts/doc-stack).

## Files

| File | Purpose |
| --- | --- |
| `versions.tf` | Terraform and AWS provider constraints |
| `providers.tf` | AWS provider and default tags |
| `variables.tf` | Region, GitHub repository, ECR, and role settings |
| `ecr.tf` | ECR repositories and lifecycle policies |
| `github-oidc.tf` | GitHub OIDC provider, trust policy, and ECR permissions |
| `outputs.tf` | Values to copy into GitHub Actions configuration |
| `terraform.tfvars.example` | Example variables file |

## Prerequisites

- Terraform 1.6 or newer
- AWS credentials with permission to manage ECR and IAM
- The AWS CLI is not required by this stack, but is useful for verification

## Usage

From `sre/terraform`:

```sh
cp terraform.tfvars.example terraform.tfvars
# edit terraform.tfvars for your account, region, and GitHub repository

terraform init
terraform fmt -check -recursive
terraform validate
terraform plan
terraform apply
```

After apply, read the outputs:

```sh
terraform output
terraform output -raw github_actions_role_arn
terraform output -json ecr_repositories
```

Then configure the GitHub repository under **Settings → Secrets and variables → Actions → Variables**:

| Variable | Value |
| --- | --- |
| `AWS_REGION` | Value of the `aws_region` output |
| `AWS_ROLE_ARN` | Value of `github_actions_role_arn` |

The workflow at [`.github/workflows/build-push-images.yml`](../../.github/workflows/build-push-images.yml) uses these variables on pushes to `master` and manual runs.

## Existing OIDC provider

If the AWS account already has the GitHub Actions OIDC provider, set:

```hcl
create_github_oidc_provider = false
github_oidc_provider_arn    = "arn:aws:iam::<account-id>:oidc-provider/token.actions.githubusercontent.com"
```

## Immutable subject claims

The role trust policy allows:

```text
repo:<owner>/<repo>:ref:refs/heads/master
```

For repositories created after 15 July 2026, or repositories that opted into immutable subject claims, the OIDC subject includes owner and repository IDs:

```text
repo:<owner>@<owner-id>/<repo>@<repo-id>:ref:refs/heads/master
```

If the pipeline fails to assume the role, inspect the token subject and set `github_oidc_subject` explicitly in `terraform.tfvars`.

To allow manual workflow runs from other branches, set the subject to `repo:<owner>/<repo>:*` or another narrower pattern.

## Remote state

Local state is used by default for learning and individual use. Before sharing this stack or adding EKS, configure an S3 backend in `versions.tf` and create the bucket separately:

```hcl
terraform {
  backend "s3" {
    bucket       = "your-terraform-state-bucket"
    key          = "doc-stack/terraform.tfstate"
    region       = "eu-west-1"
    encrypt      = true
    use_lockfile = true
  }
}
```

`use_lockfile` requires Terraform 1.10 or newer. Never commit `terraform.tfstate` or `terraform.tfvars`.

## Destroy

```sh
terraform destroy
```

`terraform destroy` removes IAM resources and ECR repositories. ECR repositories that still contain images cannot be deleted unless they are emptied or `force_delete = true` is set on the repository resource. Do not destroy the OIDC provider if other workflows in the account depend on it.
