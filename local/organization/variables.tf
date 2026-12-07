variable "prefix" {
  description = "Prefix for every ID, so a sandbox run is easy to spot and clean up."
  type        = string
  default     = "tf-sandbox"
}

variable "on_call_user_id" {
  description = "An organization member for the escalation's second step to page. Null pages the developer role only."
  type        = string
  default     = null
}

variable "create_project" {
  description = "Also create a scratch project. Off by default: plans cap how many projects an organization has."
  type        = bool
  default     = false
}

variable "project_region" {
  description = "Region for the scratch project. Null takes the server's default."
  type        = string
  default     = null
}

variable "domain" {
  description = <<-EOT
    A domain you control, such as sandbox.example.com, to add to the
    organization along with a few DNS records. Null skips all of it. Records
    resolve only once the registrar delegates the domain to appwrite_nameservers.
  EOT
  type        = string
  default     = null
}
