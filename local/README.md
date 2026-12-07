# Local sandbox

Hand-run Terraform configs that exercise the provider against a real Appwrite
instance. They complement the acceptance tests: when you change a resource, an
apply and a second plan here show quickly whether it round-trips cleanly.

Each directory is its own root module with its own state.

| Directory | Credentials | Creates | Cost |
|---|---|---|---|
| `local/` | project key | Auth, TablesDB, storage, functions, sites, messaging, webhooks, project settings; on Cloud also analytics, monitors and WAF rules | free |
| [`docdb/`](docdb/) | project key | DocumentsDB and VectorsDB databases, collections, indexes, documents | **billable** |
| [`dedicated/`](dedicated/README.md) | project key | A PostgreSQL, MySQL and MongoDB database with their policies, poolers and backups | **billable** |
| [`organization/`](organization/) | organization key | An escalation; opt-in a project and a domain with records | free |

## Setup

```bash
make build   # in the repository root
```

Copy [`terraformrc`](terraformrc) to `~/.terraformrc`, or point
`TF_CLI_CONFIG_FILE` at a copy, and set the absolute path to your clone. Then
skip `terraform init`: with `dev_overrides` in place it would try to fetch the
provider from the registry. The override warning on every command is expected.

```bash
export APPWRITE_ENDPOINT="https://cloud.appwrite.io/v1"
export APPWRITE_PROJECT_ID="<project-id>"
export APPWRITE_API_KEY="<project key>"   # an organization key for organization/
export APPWRITE_ORGANIZATION_ID="<organization-id>"   # organization/ only
```

Use a scratch project. The configs change project-wide settings such as auth
policies and platforms; `terraform destroy` returns them to Appwrite's defaults.

## Opt-in pieces

Anything that needs something outside Appwrite, or costs money, is off until a
variable turns it on. Put these in a `terraform.tfvars` next to the config
(gitignored).

| Variable | Where | Turns on |
|---|---|---|
| `cloud = false` | `local/` | Leaves out the Cloud-only analytics, monitor and WAF resources, for Community Edition |
| `escalation_id` | `local/` | Pages the `organization/` escalation from the http monitor |
| `proxy_domain` | `local/` | A proxy rule serving the landing page site on that domain |
| `smtp = {...}` | `local/` | Custom SMTP and a verification email template |
| `create_project` | `organization/` | A scratch project |
| `domain` | `organization/` | That domain plus a CNAME and a TXT record |
| `create_branches`, `backup_storage` | `dedicated/` | See its [README](dedicated/README.md) |

## Not covered

- `appwrite_project_key`: Appwrite has no route to create one. Make a key in the
  Console and import it.
- `appwrite_domain_nameservers_verification`: blocks until the registrar
  delegates the domain.
- `appwrite_domain_nameservers`: only works on a domain registered through
  Appwrite.
- `appwrite_project_oauth_provider`, `appwrite_project_auth_methods`,
  `appwrite_project_protocols` and `appwrite_project_services`: they need real
  OAuth apps or switch off things the rest of the sandbox relies on. The
  [examples](../examples/resources/) show them.
- VCS deployments: they need a connected Git installation. They are commented
  out in `functions.tf` and `sites.tf`.
