variable "ci_app_id" {
  description = "ID of a console app, such as a CI integration, to install on the organization."
  type        = string
}

resource "appwrite_organization_installation" "ci" {
  app_id = var.ci_app_id

  # The projects the installation is authorized for, in the shape the
  # Appwrite Console stores them.
  authorization_details = jsonencode([
    { type = "project", identifiers = ["website", "api"] },
  ])
}
