variable "cloud" {
  description = <<-EOT
    Also manage the resources only Appwrite Cloud serves: analytics properties,
    monitors and WAF rules. Set to false against a Community Edition instance.
  EOT
  type        = bool
  default     = true
}

variable "monitor_url" {
  description = "The URL the http monitor probes. The default answers 200, so the monitor stays quiet."
  type        = string
  default     = "https://cloud.appwrite.io/v1/health/version"
}

variable "escalation_id" {
  description = <<-EOT
    An escalation for the http monitor to page, such as the escalation_id output
    of local/organization. Null leaves the monitor notifying organization roles
    directly.
  EOT
  type        = string
  default     = null
}

variable "proxy_domain" {
  description = <<-EOT
    A domain you control, such as sandbox.example.com, to serve the landing page
    site on. Null skips the proxy rule. The rule stays unverified until the
    domain's DNS points at Appwrite.
  EOT
  type        = string
  default     = null
}

variable "smtp" {
  description = <<-EOT
    Custom SMTP for the project. Null keeps Appwrite's own mail delivery, and
    skips the email template too: Appwrite accepts custom templates only while
    custom SMTP is enabled.

    The password is write-only, so Terraform cannot see it change: raise
    password_version along with it to send a new one.
  EOT
  type = object({
    host             = string
    port             = optional(number, 587)
    username         = string
    password         = string
    password_version = optional(number, 1)
    sender_email     = string
    sender_name      = optional(string, "Terraform sandbox")
  })
  default   = null
  sensitive = true
}
