variable "project" {
  type        = string
  description = "ID of the existing GCP project that hosts the minectl-fn services."
  default     = "minectl-fn"
}

variable "region" {
  type        = string
  description = "GCP region for the Cloud Run services and the Artifact Registry repository."
  default     = "europe-west4"
}

variable "image_tag" {
  type        = string
  description = "Image tag that the Cloud Run services use when Terraform creates them."
  default     = "latest"
}

variable "github_repository" {
  type        = string
  description = "GitHub repository (owner/name) whose main branch can push and deploy the images through Workload Identity Federation."
  default     = "dirien/minectl-fn"
}
