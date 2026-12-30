resource "appwrite_function" "hello_world" {
  name       = "hello-world"
  runtime    = "node-26"
  entrypoint = "index.js"
  commands   = "npm install"
}

resource "appwrite_function" "scheduled" {
  name     = "daily-cleanup"
  runtime  = "node-26"
  schedule = "0 0 * * *"
  timeout  = 60
}

resource "appwrite_function" "hourly" {
  name     = "sync-inventory"
  runtime  = "node-26"
  interval = 60
}

resource "appwrite_function" "event_driven" {
  name       = "on-user-create"
  runtime    = "node-26"
  events     = ["users.*.create"]
  entrypoint = "index.js"
  execute    = ["any"]
}
