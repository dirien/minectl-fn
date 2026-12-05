output "service_uris" {
  description = "Default run.app URI of each Cloud Run service, keyed by function."
  value       = { for key, service in google_cloud_run_v2_service.fn : key => service.uri }
}

output "repository_url" {
  description = "Docker registry URL of the Artifact Registry repository for the images."
  value       = local.registry
}

output "domain_mapping_records" {
  description = "DNS records that each domain mapping expects, keyed by domain."
  value = {
    for mapping in google_cloud_run_domain_mapping.fn :
    mapping.name => mapping.status[0].resource_records
  }
}

output "workload_identity_provider" {
  description = "Full resource name of the Workload Identity Federation provider. Set it as the GCP_WORKLOAD_IDENTITY_PROVIDER repository variable."
  value       = google_iam_workload_identity_pool_provider.github.name
}

output "ci_service_account_email" {
  description = "Email of the CI service account. Set it as the GCP_CI_SERVICE_ACCOUNT repository variable."
  value       = google_service_account.ci.email
}
