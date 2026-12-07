output "escalation_id" {
  description = "Pass this to local/ as escalation_id."
  value       = appwrite_escalation.on_call.id
}

output "project_id" {
  value = one(appwrite_project.scratch[*].id)
}

output "nameservers" {
  description = "Point the domain's registrar at these to delegate DNS to Appwrite."
  value       = one(appwrite_domain.sandbox[*].appwrite_nameservers)
}

output "nameservers_verified" {
  value = one(data.appwrite_domain.sandbox[*].nameservers_verified)
}
