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
