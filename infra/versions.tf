terraform {
  required_version = ">= 1.7"

  required_providers {
    google = {
      source  = "hashicorp/google"
      version = "~> 8.12"
    }
  }

  # State lives in Pulumi Cloud. The workspace name maps to project
  # "minectl-fn" and stack "prod" in the "ediri" organization.
  backend "remote" {
    hostname     = "tf.pulumi.com"
    organization = "ediri"

    workspaces {
      name = "minectl-fn_prod"
    }
  }
}
