terraform {
  required_version = ">= 1.3"

  required_providers {
    appwrite = {
      source = "appwrite/appwrite"
    }
  }
}

# Everything here is scoped to the organization rather than a project, so it
# needs an organization API key. Configuration comes from the environment so no
# credentials land in a file:
#
#   export APPWRITE_ENDPOINT="https://cloud.appwrite.io/v1"
#   export APPWRITE_ORGANIZATION_ID="<organization-id>"
#   export APPWRITE_API_KEY="<organization key>"
#
# The provider always wants api_key, and organization_api_key falls back to it,
# so the organization key in APPWRITE_API_KEY is enough on its own.
provider "appwrite" {}
