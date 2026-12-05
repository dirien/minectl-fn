locals {
  apis = toset([
    "run.googleapis.com",
    "artifactregistry.googleapis.com",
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
    # Images are deployed outside Terraform (gcloud run deploy), so a new
    # image or the client that deployed it must not cause drift.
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
