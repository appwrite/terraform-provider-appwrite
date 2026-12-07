resource "appwrite_storage_bucket" "reports" {
  name = "reports"
}

resource "appwrite_storage_file" "report" {
  bucket_id = appwrite_storage_bucket.reports.id
  name      = "report.pdf"
  file_path = "reports/report.pdf"
}

resource "appwrite_storage_file_token" "report" {
  bucket_id = appwrite_storage_bucket.reports.id
  file_id   = appwrite_storage_file.report.id
  expire    = "2030-01-01T00:00:00Z"

  # A token stops working when its file is replaced, even under the same ID,
  # so issue a new one whenever the file changes.
  lifecycle {
    replace_triggered_by = [appwrite_storage_file.report]
  }
}

output "report_url" {
  value     = "https://cloud.appwrite.io/v1/storage/buckets/${appwrite_storage_bucket.reports.id}/files/${appwrite_storage_file.report.id}/view?project=${appwrite_storage_file_token.report.project_id}&token=${appwrite_storage_file_token.report.secret}"
  sensitive = true
}
