# Who a monitor's alert pages, step by step, until someone acknowledges it.
# Feed the escalation_id output to local/ as escalation_id to wire it to the
# sandbox's http monitor.
resource "appwrite_escalation" "on_call" {
  id   = "${var.prefix}-on-call"
  name = "Sandbox on call"

  steps = [
    { roles = ["owner"] },
    {
      delay    = 900
      roles    = ["developer"]
      user_ids = var.on_call_user_id == null ? [] : [var.on_call_user_id]
    },
  ]

  repeat = 1
}
