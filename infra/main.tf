locals {
  apis = toset([
    "run.googleapis.com",
    "artifactregistry.googleapis.com",
    "iam.googleapis.com",
    "iamcredentials.googleapis.com",
    "sts.googleapis.com",
  ])

  registry = google_artifact_registry_repository.minectl.registry_uri

  # One entry per function. The key is a short handle, image is the name of
  # the image in the Artifact Registry repository, and domain is the custom
  # domain that is mapped to the service.
  services = {
    java-version = {
      name   = "minectl-java-version"
      image  = "java-version"
      domain = "java-version.minectl.ediri.online"
    }
    bedrock-version = {
      name   = "minectl-bedrock-version"
      image  = "bedrock-version"
      domain = "bedrock-version.minectl.ediri.online"
    }
    install-script = {
      name   = "minectl-install-script"
      image  = "install-script"
      domain = "get.minectl.dev"
    }
  }
}

resource "google_project_service" "apis" {
  for_each = local.apis

  service            = each.value
  disable_on_destroy = false
}

resource "google_artifact_registry_repository" "minectl" {
  repository_id = "minectl"
  location      = var.region
  format        = "DOCKER"
  description   = "Container images of the minectl-fn Cloud Run services."

  depends_on = [google_project_service.apis["artifactregistry.googleapis.com"]]
}

resource "google_cloud_run_v2_service" "fn" {
  for_each = local.services

  name                = each.value.name
  location            = var.region
  ingress             = "INGRESS_TRAFFIC_ALL"
  deletion_protection = true

  template {
    service_account = google_service_account.run.email

    # First generation execution environment runs in the gVisor sandbox.
    execution_environment = "EXECUTION_ENVIRONMENT_GEN1"

    scaling {
      max_instance_count = 100
    }

    containers {
      image = "${local.registry}/${each.value.image}:${var.image_tag}"

      # Every cmd/ main reads PORT and defaults to 8080.
      ports {
        container_port = 8080
      }
    }
  }

  lifecycle {
    # The build workflow deploys new images from CI (deploy-cloudrun), so a
    # new image or the client that deployed it must not cause drift.
    ignore_changes = [
      client,
      client_version,
      template[0].containers[0].image,
    ]
  }

  depends_on = [google_project_service.apis["run.googleapis.com"]]
}

resource "google_cloud_run_domain_mapping" "fn" {
  for_each = local.services

  name     = each.value.domain
  location = google_cloud_run_v2_service.fn[each.key].location

  metadata {
    namespace = var.project
  }

  spec {
    route_name = google_cloud_run_v2_service.fn[each.key].name
  }

  lifecycle {
    # Cloud Run adds its own annotations to the mapping.
    ignore_changes = [
      metadata[0].annotations,
    ]
  }
}

resource "google_cloud_run_v2_service_iam_member" "public_invoker" {
  for_each = local.services

  project  = google_cloud_run_v2_service.fn[each.key].project
  location = google_cloud_run_v2_service.fn[each.key].location
  name     = google_cloud_run_v2_service.fn[each.key].name
  role     = "roles/run.invoker"
  member   = "allUsers"
}

# Runtime identity of the Cloud Run services. It replaces the default compute
# service account and has no project roles.
resource "google_service_account" "run" {
  account_id   = "minectl-fn-run"
  display_name = "minectl-fn Cloud Run runtime"
  description  = "Runtime identity of the minectl-fn Cloud Run services."

  depends_on = [google_project_service.apis["iam.googleapis.com"]]
}

# Workload Identity Federation for GitHub Actions. The build workflow
# exchanges its GitHub OIDC token for short-lived GCP credentials, so no
# service account key is stored anywhere.
resource "google_iam_workload_identity_pool" "github" {
  workload_identity_pool_id = "github"
  display_name              = "GitHub Actions"
  description               = "Identities of GitHub Actions workflows."

  depends_on = [
    google_project_service.apis["iam.googleapis.com"],
    google_project_service.apis["sts.googleapis.com"],
  ]
}

resource "google_iam_workload_identity_pool_provider" "github" {
  workload_identity_pool_id          = google_iam_workload_identity_pool.github.workload_identity_pool_id
  workload_identity_pool_provider_id = "github-actions"
  display_name                       = "GitHub Actions OIDC"
  description                        = "GitHub Actions OIDC tokens of ${var.github_repository} on main."

  attribute_mapping = {
    "google.subject"       = "assertion.sub"
    "attribute.repository" = "assertion.repository"
    "attribute.ref"        = "assertion.ref"
  }

  # Only workflow runs on the main branch of this repository can exchange a
  # token. Pull requests, other branches and forks get no credentials.
  attribute_condition = "assertion.repository == \"${var.github_repository}\" && assertion.ref == \"refs/heads/main\""

  oidc {
    issuer_uri = "https://token.actions.githubusercontent.com"
  }
}

# Identity of the build workflow. It can push to the minectl repository and
# deploy the three services. It has no project roles.
resource "google_service_account" "ci" {
  account_id   = "minectl-fn-ci"
  display_name = "minectl-fn CI"
  description  = "GitHub Actions identity that pushes and deploys the minectl-fn images."

  depends_on = [google_project_service.apis["iam.googleapis.com"]]
}

resource "google_service_account_iam_member" "ci_workload_identity_user" {
  service_account_id = google_service_account.ci.name
  role               = "roles/iam.workloadIdentityUser"
  member             = "principalSet://iam.googleapis.com/${google_iam_workload_identity_pool.github.name}/attribute.repository/${var.github_repository}"

  depends_on = [google_project_service.apis["iamcredentials.googleapis.com"]]
}

resource "google_artifact_registry_repository_iam_member" "ci_writer" {
  project    = google_artifact_registry_repository.minectl.project
  location   = google_artifact_registry_repository.minectl.location
  repository = google_artifact_registry_repository.minectl.name
  role       = "roles/artifactregistry.writer"
  member     = google_service_account.ci.member
}

resource "google_cloud_run_v2_service_iam_member" "ci_developer" {
  for_each = local.services

  project  = google_cloud_run_v2_service.fn[each.key].project
  location = google_cloud_run_v2_service.fn[each.key].location
  name     = google_cloud_run_v2_service.fn[each.key].name
  role     = "roles/run.developer"
  member   = google_service_account.ci.member
}

# A deploy runs the new revision as the runtime account, so the CI account
# must be able to act as it.
resource "google_service_account_iam_member" "ci_run_service_account_user" {
  service_account_id = google_service_account.run.name
  role               = "roles/iam.serviceAccountUser"
  member             = google_service_account.ci.member
}
