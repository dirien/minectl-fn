# minectl-fn infrastructure

Terraform configuration for the minectl-fn services in the GCP project
`minectl-fn` (region `europe-west4`). It manages:

- the `run.googleapis.com` and `artifactregistry.googleapis.com` APIs,
- the `minectl` Artifact Registry Docker repository,
- the Cloud Run services `minectl-java-version`, `minectl-bedrock-version` and
  `minectl-install-script`,
- the domain mappings `java-version.minectl.ediri.online`,
  `bedrock-version.minectl.ediri.online` and `get.minectl.dev`,
- public (`allUsers`) `roles/run.invoker` access to each service.

The GCP project and the DNS records (CNAME to `ghs.googlehosted.com`) are not
managed here.

State is stored in Pulumi Cloud with the Terraform `remote` backend
(`tf.pulumi.com`, organization `ediri`, workspace `minectl-fn_prod`). Pulumi
Cloud shows it as project `minectl-fn`, stack `prod`.

## Requirements

- Terraform >= 1.7 (CI uses 1.17.x)
- TFLint v0.66.0
- gcloud and Docker
- A Pulumi Cloud access token with write access to the `ediri` organization
- A GCP account that has verified `ediri.online` and `minectl.dev` in Google
  Search Console. Domain mappings fail without this. Keep the domains verified
  for the account that deploys.

## Bootstrap

A Cloud Run service needs an existing image, so the first setup runs in steps.

1. Delete the old hand-made Cloud Run services and domain mappings. A domain
   can map to only one service.
2. Log in to the state backend and initialize:

   ```bash
   terraform login tf.pulumi.com   # or export TF_TOKEN_tf_pulumi_com=<token>
   gcloud auth application-default login
   cd infra
   terraform init
   ```

3. Create the Artifact Registry repository. This also enables the APIs
   through `depends_on`:

   ```bash
   terraform apply -target=google_artifact_registry_repository.minectl
   ```

4. Build and push the three images from the repository root:

   ```bash
   gcloud auth configure-docker europe-west4-docker.pkg.dev
   make docker-build-java-version docker-push-java-version
   make docker-build-bedrock-version docker-push-bedrock-version
   make docker-build-install-script docker-push-install-script
   ```

5. Apply the rest:

   ```bash
   cd infra
   terraform apply
   ```

   The managed certificates for the domain mappings take a while to
   provision. `terraform output domain_mapping_records` shows the DNS records
   that each mapping expects.

## Deploy a new image

Terraform ignores changes to the container image. To deploy, push a new image
and roll it out:

```bash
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
