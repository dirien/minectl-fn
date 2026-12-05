# minectl-fn infrastructure

Terraform configuration for the minectl-fn services in the GCP project
`minectl-fn` (region `europe-west4`). It manages:

- the `run.googleapis.com`, `artifactregistry.googleapis.com`,
  `iam.googleapis.com`, `iamcredentials.googleapis.com` and
  `sts.googleapis.com` APIs,
- the `minectl` Artifact Registry Docker repository,
- the Cloud Run services `minectl-java-version`, `minectl-bedrock-version` and
  `minectl-install-script`, which run as the `minectl-fn-run` service account,
- the domain mappings `java-version.minectl.ediri.online`,
  `bedrock-version.minectl.ediri.online` and `get.minectl.dev`,
- public (`allUsers`) `roles/run.invoker` access to each service,
- the Workload Identity Federation pool `github` and its provider
  `github-actions` for GitHub Actions OIDC tokens,
- the `minectl-fn-ci` service account for the `build` workflow, with:
  - `roles/iam.workloadIdentityUser` for workflow runs of
    `dirien/minectl-fn`,
  - `roles/artifactregistry.writer` on the `minectl` repository,
  - `roles/run.developer` on the three services,
  - `roles/iam.serviceAccountUser` on `minectl-fn-run`.

The CI account has no project-level role. The provider accepts only tokens of
the `main` branch of `dirien/minectl-fn`, so pull requests, other branches and
forks cannot get GCP credentials. No service account key exists.

The GCP project and the DNS records (CNAME to `ghs.googlehosted.com`) are not
managed here.

State is stored in Pulumi Cloud with the Terraform `remote` backend
(`tf.pulumi.com`, organization `ediri`, workspace `minectl-fn_prod`). Pulumi
Cloud shows it as project `minectl-fn`, stack `prod`. Only the state lives in
Pulumi Cloud. Every `plan` and `apply` runs locally, with your own GCP
credentials.

## Requirements

- Terraform >= 1.7 (CI uses 1.17.x)
- TFLint v0.66.0
- gcloud
- The GitHub CLI (`gh`), with admin access to `dirien/minectl-fn`, to set the
  repository variables and start the `build` workflow
- Docker is optional. CI builds and pushes the images. Local builds are only a
  fallback on amd64 hosts, see [Deploy a new image](#deploy-a-new-image).
- A Pulumi Cloud access token with write access to the `ediri` organization
- The Pulumi CLI, for the one-time stack tag step in the bootstrap. It uses the
  same Pulumi Cloud access token (`pulumi login` or `PULUMI_ACCESS_TOKEN`).
- A GCP account that has verified `ediri.online` and `minectl.dev` in Google
  Search Console. Domain mappings fail without this. Keep the domains verified
  for the account that deploys.

## Bootstrap

A Cloud Run service needs an existing image, so the first setup runs in steps.
CI builds and pushes the images, so the bootstrap needs no local Docker.

1. Delete the old hand-made Cloud Run services and domain mappings. A domain
   can map to only one service, and Terraform must create the services itself.
   The old resources are the services `minect-java-version`,
   `minectl-bedrock-version` and `minectl-install-script`, and the domain
   mappings `java-version.minectl.ediri.online`,
   `bedrock-version.minectl.ediri.online` and `get.minectl.dev`.

   The old Java service is named `minect-java-version`. This is a typo from
   the original Cloud Console deploy (#27). The Terraform-managed service is
   `minectl-java-version`. Step 6 creates it.

   ```bash
   for domain in java-version.minectl.ediri.online \
       bedrock-version.minectl.ediri.online get.minectl.dev; do
     gcloud beta run domain-mappings delete --domain "$domain" \
       --project minectl-fn --region europe-west4 --quiet
   done

   for service in minect-java-version minectl-bedrock-version \
       minectl-install-script; do
     gcloud run services delete "$service" \
       --project minectl-fn --region europe-west4 --quiet
   done
   ```

   In a new project these resources do not exist. Skip this step there.

2. Log in to the state backend and initialize:

   ```bash
   terraform login tf.pulumi.com   # or export TF_TOKEN_tf_pulumi_com=<token>
   gcloud auth application-default login
   cd infra
   terraform init
   ```

   Then switch the stack to local execution:

   ```bash
   pulumi stack tag set terraform:execution-mode local -s ediri/minectl-fn/prod
   ```

   Stacks that the Terraform CLI creates default to
   [remote execution](https://www.pulumi.com/docs/integrations/terraform/remote-execution/).
   Remote runs fail with a 403 and have no GCP credentials. You must set this
   tag only once per stack.

   For a one-off run without the tag, set `export TF_FORCE_LOCAL_BACKEND=1`.
   Terraform then keeps the state in Pulumi Cloud and runs the operation
   locally.

   Stack tags are not part of the Terraform code. The `remote` backend block
   has no setting for the execution mode. A resource in this configuration
   cannot set the tag either: while the stack is in remote mode, the `apply`
   that would create the resource itself runs remotely and fails. Each new
   workspace, for example a future `minectl-fn_staging`, needs the same tag
   after its first `terraform init`.

3. Create the Artifact Registry repository and the CI identity. This also
   enables the APIs:

   ```bash
   terraform apply \
     -target=google_project_service.apis \
     -target=google_artifact_registry_repository.minectl \
     -target=google_iam_workload_identity_pool.github \
     -target=google_iam_workload_identity_pool_provider.github \
     -target=google_service_account.ci \
     -target=google_service_account_iam_member.ci_workload_identity_user \
     -target=google_artifact_registry_repository_iam_member.ci_writer
   ```

4. Set the repository variables that the `build` workflow uses. The provider
   name contains the project number, so it comes from the Terraform output:

   ```bash
   gh variable set GCP_WORKLOAD_IDENTITY_PROVIDER --repo dirien/minectl-fn \
     --body "$(terraform output -raw workload_identity_provider)"
   gh variable set GCP_CI_SERVICE_ACCOUNT --repo dirien/minectl-fn \
     --body "$(terraform output -raw ci_service_account_email)"
   ```

   These are repository variables, not secrets. They hold no credentials.

5. Run the `build` workflow on `main` to build and push the three images.

   Google IAM changes are eventually consistent. Wait a few minutes after
   step 3 before you start the workflow. Otherwise the `docker` jobs can fail
   in `google-github-actions/auth`, see [Troubleshooting](#troubleshooting).

   ```bash
   gh workflow run build --repo dirien/minectl-fn --ref main
   gh run watch --repo dirien/minectl-fn
   ```

   The `docker` jobs push each image with the commit SHA tag and `latest`.
   The `deploy` jobs show a "Deploy skipped" notice, because the services do
   not exist yet. They do not fail.

6. Apply the rest:

   ```bash
   terraform apply
   ```

   Terraform creates the services with the `latest` images. The managed
   certificates for the domain mappings take a while to provision.
   `terraform output domain_mapping_records` shows the DNS records that each
   mapping expects.

## Troubleshooting

An error like `[403] You do not have permission to perform this operation`
with a `https://tf.pulumi.com/app/.../runs/...` URL means that the stack is
still in remote mode. Check the tag:

```bash
pulumi stack tag ls -s ediri/minectl-fn/prod
```

The output must show `terraform:execution-mode  local`. If not, set the tag
as shown in Bootstrap step 2.

An error like `Permission 'iam.serviceAccounts.getAccessToken' denied` in the
`google-github-actions/auth` step right after the bootstrap means that the
IAM binding from Bootstrap step 3 is not effective yet. Google IAM changes can
take several minutes. Wait a few minutes, then rerun the failed jobs:

```bash
gh run list --repo dirien/minectl-fn --workflow build   # shows the run id
gh run rerun <run-id> --failed --repo dirien/minectl-fn
```

To avoid the error, wait before you start the workflow, as Bootstrap step 5
says.

## Deploy a new image

Merge to `main`. The `build` workflow then builds the three images for
`linux/amd64`, pushes them with the commit SHA tag and `latest`, and deploys
the commit SHA image to each Cloud Run service. Deploys on `main` run one
after the other and never cancel each other.

To redeploy without a code change, run the workflow manually on `main`:

```bash
gh workflow run build --repo dirien/minectl-fn --ref main
```

Pull requests only build the images. They do not push or deploy.

Terraform ignores changes to the container image, and the deploy adds no
labels, so `terraform plan` shows no changes after a CI deploy. CI changes only
the image. Change the service account, environment and other settings in
Terraform.

Fallback for amd64 hosts only: Cloud Run runs only `linux/amd64` images, and
the `make` targets build for the host architecture. On an arm64 machine, for
example Apple Silicon, use the workflow instead. On an amd64 host:

```bash
gcloud auth configure-docker europe-west4-docker.pkg.dev
make docker-build-java-version docker-push-java-version
gcloud run deploy minectl-java-version \
  --project minectl-fn --region europe-west4 \
  --image europe-west4-docker.pkg.dev/minectl-fn/minectl/java-version:latest
```

If Terraform should own deploys, remove `template[0].containers[0].image` from
`ignore_changes` in `main.tf` and set `image_tag`.

## Lint

From the repository root:

```bash
make tf-lint
```

This runs `terraform fmt -check`, `terraform init -backend=false`,
`terraform validate` and TFLint with the `terraform` ruleset (preset `all`)
and the `google` ruleset. Every finding fails the target. Fix findings in
code. To disable a rule for one block, use an inline
`# tflint-ignore: <rule> # <reason>` comment.

The `build` GitHub Actions workflow runs the same checks on every push and
pull request. Maintainers should mark its `terraform` job as a required status
check on `main`.
