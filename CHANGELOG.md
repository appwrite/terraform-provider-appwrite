# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Fixed

- The `appwrite_domain` data source can find a domain by `domain` when its ID
  is not the MD5 of its lowercase name, as with a domain bought or transferred
  through Appwrite. The query it fell back to sent the name as a nested list,
  which Appwrite refused as an invalid query value
- `appwrite_project_key` reads, updates and deletes keys through the
  organization's console routes, `/v1/organization/projects/:projectId/keys`.
  Appwrite refuses an organization API key on the project-scoped
  `/v1/project/keys` routes, so since then every plan that refreshed a
  project key failed with "Organization API keys can only be used with the
  console project"
- `appwrite_project_key`'s docs and error guidance name the scopes those
  routes check, `organization.projects.keys.read` and
  `organization.projects.keys.write`, instead of `keys.read` and `keys.write`
- Replacing an `appwrite_function_deployment` or `appwrite_site_deployment`
  no longer deletes the active deployment. Terraform destroys before it
  creates, so the function or site was left with nothing to serve, and
  nothing to roll back to once Appwrite refuses the new deployment on a
  frozen runtime. The active deployment is dropped from state with a warning
  and left in Appwrite; `create_before_destroy` deletes it once the new one
  is active
- `appwrite_function` and `appwrite_site` send `runtime` / `build_runtime`
  only when it changes. Once Appwrite has migrated a function or site to a
  runtime's replacement, the configured runtime stays in state, so a plan no
  longer tries to switch it back, which Appwrite either performs or refuses

### Changed

- `appwrite_monitor` clears an `http` monitor's `headers` in place when every
  entry is removed, instead of replacing the monitor. It needs an Appwrite
  that accepts an empty `headers` object on update
- The examples and docs use `node-26` instead of `node-22`

### Added

- `appwrite_function` and `appwrite_site` report `stage` (supported,
  deprecated, frozen, migrated or removed) and `replacement` for their
  runtime, and `terraform plan` warns once the configured runtime is
  deprecated, with its dates and replacement. Both are null on an Appwrite
  that does not report runtime stages

- `appwrite_project_auth_policies` manages `passkey_rp_id` (Appwrite 2.4.0
  or later), `password_rotation` (2.5.0 or later) and `deny_realtime_guests`
  (2.7.0 or later). On an older server, leaving them at their defaults still
  works
- `appwrite_project_labels` manages the labels the Console filters a project's
  listing by, and `appwrite_project_prefs` the project's preferences as a
  JSON-encoded object compared as JSON. Both are singletons; destroying one
  empties it. They need a project key with the `project.read` and
  `project.write` scopes, and `appwrite_project_prefs` needs Appwrite 2.7.0 or
  later. `appwrite_project` cannot set labels, since its organization route
  takes only the name
- `appwrite_project_ldap` configures LDAP sign-in for a project. The bind
  password is write-only, set with `bind_password_wo` and
  `bind_password_wo_version`. Enabling it needs the project's LDAP add-on, and
  Appwrite connects to the directory on every save; destroying it disables
  LDAP and clears the configuration. It needs the `project.read` and
  `project.ldap.write` scopes; Appwrite Cloud only
- `appwrite_project_environment` manages a project's environments, such as
  staging. `resources` copies the project in once, at creation: users come
  with their password hashes, newest first, at most 90. It needs the
  `project.read` and `project.write` scopes; Appwrite Cloud only, on the Pro
  plan or higher
- Apps on Appwrite Cloud projects, the OAuth2 clients a project's own OAuth2
  server issues tokens to. They need a project key with the `apps.read` and
  `apps.write` scopes:
  - `appwrite_app` manages an app: redirect URIs, client type, consent-screen
    details, labels, the owning team and the scopes it asks for when a team
    installs it. Removing `team_id` leaves the owner as it is, since Appwrite
    cannot take an app away from its team, and the `official` label is
    refused, because Appwrite then refuses every change to the app, including
    its deletion
  - `appwrite_app_secret` creates a client secret for a confidential app.
    Appwrite shows it only at creation, so it is kept in state as sensitive
    and an imported secret has none; destroying it revokes it
  - `appwrite_app_key` creates a key the app's backend uses to list its
    installations and create installation access tokens; destroying it
    revokes it
- `appwrite_auth_team_installation` installs a project's app on one of the
  project's teams, with optional `authorization_details`. It needs a project
  key with the `teams.read` and `teams.write` scopes; Appwrite Cloud only
- `appwrite_organization_installation` installs an app registered on the
  Appwrite Console on an organization. It needs an organization key created
  by an owner, with the `organization.installations.read` and
  `organization.installations.write` scopes; Appwrite Cloud only
- `appwrite_storage_file_token` manages a token that lets anyone holding its
  `secret` view or download one file, whatever the bucket's permissions say.
  `expire` updates in place, and `secret` is a sensitive computed value
  Appwrite returns on every read, so it is available after import too. It
  needs a project key with the `tokens.read` and `tokens.write` scopes
- `appwrite_analytics_annotation` manages a note that marks a point in time on
  an analytics property's charts. It needs a project key with the
  `analytics.read` and `analytics.write` scopes; Appwrite Cloud only
- `appwrite_organization_membership` manages the members of an Appwrite Cloud
  organization and their roles. With an organization key Appwrite adds the
  member at once, with no invitation email. It needs an organization key with
  the `organization.memberships.read` and `organization.memberships.write`
  scopes; granting `owner` needs a key an owner created
- Data sources for `appwrite_monitor`, `appwrite_waf_rule`,
  `appwrite_analytics_property` and `appwrite_proxy_rule`, read by ID with the
  matching `*.read` scope; `appwrite_proxy_rule` can also be read by `domain`.
  A monitor's `headers` and a WAF rule's password are not exposed. Also
  `appwrite_escalation` and `appwrite_project`, read by ID with an
  organization key holding `escalations.read` or `projects.read`
- `appwrite_waf_rule` supports password challenges: `challenge_type =
  "password"` asks a visitor to a function or site for a password, set with
  `password` or the write-only `password_wo`, and `attempts` and
  `attempts_interval` limit wrong passwords per IP. Appwrite keeps only a
  hash, so the password is never read back. Appwrite Cloud only
- `appwrite_site` manages `analytics`, which injects the analytics tracker
  into the site's production domains. Turning it on needs the
  `analytics.write` scope as well as `sites.write`. On Community Edition it
  reads `false` and sends no request unless set to `true`. The `appwrite_site`
  data source reports it too
- `appwrite_proxy_rule` accepts `type = "smtp"`, which executes the function
  named by `resource_id` for each email the domain receives. The function
  needs email triggering turned on. Appwrite Cloud only
- `appwrite_auth_user` can create a user from an existing password hash with
  `password_hash`: `argon2`, `bcrypt`, `md5`, `phpass`, `sha`, `scrypt` or
  `scryptModified`, with each algorithm's settings checked at plan time. It
  needs `email`, is sensitive, conflicts with `password` and `password_wo`,
  and changing it replaces the user
- `appwrite_auth_user` manages `prefs`, a JSON-encoded object compared like
  `appwrite_auth_team`'s so key order is not drift, and `mfa`. Both are left
  as the server holds them when unset
- `appwrite_monitor` manages a monitor on a project: an `http`, `dns`, `tcp`
  or `smtp` probe of a target, or a `usage` check of a metric against a
  threshold, with `rules` written as JSON query strings. One resource covers
  every type, picked by `type`. The project key needs the `monitors.read` and
  `monitors.write` scopes; probe monitors are served by Appwrite Cloud
- `appwrite_escalation` manages who an organization's monitors notify, step by
  step, until an alert is acknowledged. Monitors name one with
  `escalation_id`. It needs an organization key with the `escalations.read`
  and `escalations.write` scopes
- `appwrite_project_oauth_provider` accepts the `atlassian`, `bird`,
  `instagram`, `line`, `linear`, `naver`, `netlify`, `patreon`, `railway`,
  `reddit`, `roblox`, `strava`, `supabase`, `vercel`, `vk` and `workos`
  providers, which need an Appwrite that has them
- `appwrite_analytics_property` manages an analytics property on an Appwrite
  Cloud project: one website, app or agent whose events the project collects.
  `type` is `web`, `mobile` or `agent`, and the project key needs the
  `analytics.read` and `analytics.write` scopes. Self-hosted Appwrite does not
  serve the analytics API
- `appwrite_project_oauth_provider` accepts the `vipps` and `vippsSandbox`
  providers, which need an Appwrite that has them
- A project's authentication settings, authenticated with a project key:
  - `appwrite_project_auth_methods` enables or disables email and password,
    magic URL, email OTP, anonymous, invite, JWT and phone sign-in
  - `appwrite_project_auth_policies` manages the password, session, user
    limit, team membership privacy, MFA factor and sign-up email policies.
    `password_pwned` needs Appwrite 2.3.0 or later
  - `appwrite_project_mock_phone` registers a phone number that signs in with
    a fixed code instead of an SMS

  Every project already has auth methods and policies, so the two singleton
  resources take them over rather than creating anything. An attribute left
  out of the configuration is set to Appwrite's default, and destroying the
  resource resets every setting to its default. Writes to a project's auth
  settings are serialized, because Appwrite loses one of two concurrent
  writes to them
- `appwrite_project_variable`, an environment variable shared by every function
  and site in a project, authenticated with the project key's `project.read`
  and `project.write` scopes. It takes `value` or the write-only `value_wo`,
  like `appwrite_function_variable`. Appwrite makes a variable secret unless
  `secret = false` is set, and cannot make a secret one non-secret, so changing
  `secret` from `true` to `false` recreates the variable
- `appwrite_project_services` and `appwrite_project_protocols` enable and
  disable a project's API services (account, tablesdb, storage, functions and
  the rest Appwrite lets a project switch off) and its REST, GraphQL and
  WebSocket protocols, with the project key's `project.read` and
  `project.write` scopes. Only the switches set in configuration are managed;
  removing one, or destroying the resource, enables it again. Requests made
  with an API key, the provider's included, are not blocked by a disabled
  service or by disabled REST, but are blocked by disabled GraphQL
- `appwrite_auth_user_target` manages a user's messaging targets: an email address,
  phone number or push token that `appwrite_messaging_subscriber` can subscribe
  to a topic. Until now the only targets a subscriber could use were the ones
  Appwrite creates for a user's own email address and phone number, which this
  resource refuses to import because Appwrite changes and deletes them along
  with the user. Identifiers are checked against the provider type at plan
  time. `identifier`, `name` and `provider_id` update in place; removing `name`
  or `provider_id` replaces the target, since Appwrite cannot clear them
- Project email settings, authenticated with a project key:
  - `appwrite_project_smtp` configures the project's custom SMTP server, with
    the password as `password` or the write-only `password_wo`. Appwrite
    connects to the server whenever the configuration is saved enabled, so it
    must be reachable at apply time. Destroying it disables custom SMTP and
    clears the credentials and sender details. Once `secure` is set Appwrite
    cannot remove it, so a plan that removes it fails
  - `appwrite_project_email_template` replaces the default template for one
    type of email in one locale. Appwrite accepts and uses custom templates
    only while custom SMTP is enabled. Appwrite has no API to restore the
    default, so destroying it leaves the template as last applied, with a
    warning
- `appwrite_auth_team_membership` adds a user to a team by user ID, email
  address or phone number. Created with the provider's API key, the membership
  is confirmed at once and no invitation is sent. An email address or phone
  number that matches no user makes Appwrite create one, which destroying the
  membership leaves in place. A pending invitation for the same user is
  confirmed and taken over, with its roles set to `roles`. Roles change in
  place; anything else replaces the membership. Imported as
  `<team_id>/<membership_id>`
- `prefs` on `appwrite_auth_team` and the `appwrite_auth_team` data source, the
  team's shared preferences as a JSON object. A configuration without `prefs`
  leaves the team's preferences as they are. Appwrite rejects an empty object,
  so preferences cannot be cleared once set, and asking to is refused at plan
  time
- `appwrite_project_oauth_provider` configures one of a project's OAuth2
  sign-in providers, chosen by `provider_id`: its client ID and secret, whether
  it is enabled, and the settings particular to it, such as an OIDC discovery
  URL, an Okta domain or Apple's key and team IDs. It needs a project key with
  the `project.oauth2.read` and `project.oauth2.write` scopes. The secret is
  write-only on Appwrite and can be given as `client_secret_wo`. Providers
  always exist, so destroying the resource disables the provider and clears its
  credentials. Updates to providers of the same project are applied one at a
  time, because Appwrite loses all but one of several concurrent updates
- `appwrite_waf_rule` manages a web application firewall rule on an Appwrite
  Cloud project, authenticated with the project key's `wafRules.read` and
  `wafRules.write` scopes. One resource covers bypass, challenge, deny,
  rateLimit and redirect rules, chosen by `type`, with each type's settings
  checked at plan time. Conditions are JSON strings, usually written with
  `jsonencode`, and a condition stored in Appwrite's own form is not shown as
  a diff against the configured spelling. Changing `type` or a rate limit's
  `strategy`, or removing every condition, replaces the rule; everything else
  updates in place
- Domains and DNS on Appwrite Cloud, authenticated with the organization key's
  `domains.read` and `domains.write` scopes:
  - `appwrite_domain` adds a domain to an organization so Appwrite hosts its
    DNS zone, and reports the nameservers to delegate it to. Destroying it
    deletes the zone and every record in it
  - `appwrite_domain_record` manages A, AAAA, ALIAS, CAA, CNAME, HTTPS, MX, NS,
    SRV and TXT records. A name or host name value written in full, in another
    case or with a trailing dot is kept as written rather than shown as a diff
    against the relative, lowercase form Appwrite stores. Locked records, which
    Appwrite creates for its own routing, cannot be imported
  - `appwrite_domain_nameservers` sets the registrar nameservers of a domain
    registered through Appwrite. Appwrite does not report them back, so a
    change made outside Terraform is not detected, and destroying it leaves
    the nameservers as they are
  - `appwrite_domain_nameservers_verification` asks Appwrite to check a
    domain's delegation until it passes, since Appwrite otherwise only checks
    when the domain is added
  - The `appwrite_domain` data source reads a domain by ID or name, for
    managing the records of one Terraform does not own
- `appwrite_project_platform` registers a web, Android, Apple, Linux or Windows
  app as a platform of a project, chosen by `type`, so its client SDK requests
  are accepted. Authenticated with the project key's `platforms.read` and
  `platforms.write` scopes. The type's identifying argument (`hostname`,
  `application_id`, `bundle_identifier`, `package_name` or
  `package_identifier_name`) is checked at plan time, and changing it or the
  name updates the platform in place; changing `type` replaces it
- `interval` on `appwrite_function` and the `appwrite_function` data source,
  running the function every N minutes as an alternative to a cron `schedule`.
  The two conflict. Removing `interval` from the configuration stops it. Free
  and Education plans on Appwrite Cloud require at least 60
- `max_retries` on the provider. Requests that failed for a reason likely to
  pass -- `429`, `408`, and the gateway `5xx` codes -- are now retried with
  jittered exponential backoff, honoring `Retry-After` when Appwrite sends it.
  Defaults to 5; set to 0 to disable. Raising it while also raising
  `-parallelism` against a rate-limited endpoint makes throttling more likely,
  not less. A rate-limited request is retried whatever it was doing, since the
  server refused it without acting; a create or update interrupted by a server
  error or a dropped connection is not, because the server may already have
  applied it and a second attempt would duplicate the resource
- A `timeouts` block on `appwrite_function_deployment` and
  `appwrite_site_deployment`, with a 30 minute default for the build wait. The
  wait previously had no deadline at all, so a build that never finished left
  Terraform polling until it was killed -- which loses the deployment from state
- Request and response logging under `TF_LOG=DEBUG`, with API keys, JWTs,
  session cookies and dev keys redacted. Response bodies are deliberately not
  logged
- `TF_APPEND_USER_AGENT` is now honored, so Terraform Cloud, Terragrunt and
  in-house wrappers are distinguishable from a developer's laptop in Appwrite's
  logs. A framework-only provider has to implement this itself, so it previously
  had no effect
- Guides for [API key scopes](docs/guides/api-key-scopes.md) and
  [debugging](docs/guides/debugging.md)
- `appwrite_proxy_rule` supports `type = "api"`, serving the Appwrite API on a
  custom domain, and `type = "redirect"`, redirecting a domain to
  `redirect_url` with `redirect_status_code` (301, 302, 307 or 308). A redirect
  rule is attached to a site or function through `resource_id` and the new
  `redirect_resource_type`, and Appwrite deletes it along with that resource.
  `resource_id` is now optional, since API rules take none; it is still
  required for site, function and redirect rules, and each type's arguments are
  checked at plan time. Existing site and function rules plan no changes
- Two `appwrite_messaging_provider` types:
  - `ses`, for Amazon SES email, with `access_key`, `secret_key` and `region`
    alongside the existing email arguments
  - `appwrite`, for push messages delivered over Appwrite's own MQTT broker,
    with `qos` and `expiry`. Needs Appwrite 2.3.0 or later. Both are read back
    on refresh, and removing one from the configuration clears it

  The new arguments are rejected on any other type

### Changed

- Requests now identify as the provider rather than the Go SDK it is built on:
  `x-sdk-name: Terraform`, `x-sdk-language: terraform` and `x-sdk-version` set
  to the provider version. The User-Agent now leads with the Terraform version
  and keeps the Go SDK token after the provider's, so Appwrite can tell
  Terraform traffic apart from direct Go SDK use
- Every argument that cannot be changed in place now says so in its
  documentation, with the sentence "Changing this forces a new resource to be
  created." 170 attributes were affected and none of them mentioned it, so the
  only way to discover that an edit would recreate a database was to read the
  plan carefully enough
- `appwrite_tablesdb_index` documents its `created_at` and `updated_at`
  attributes, which were published with blank descriptions
- The column build wait is no longer capped at a hard-coded five minutes, which
  was too short for a backfill on a large table
- Upgraded `sdk-for-go` to `v7.9.0`, which targets Appwrite `2.4.x` and sends
  response format `2.4.0`. Required path parameters are validated before a
  request leaves the client, and JSON responses are requested with an explicit
  `accept` header
- The SDK now models nullable response fields as pointers, so a `null` from the
  API is no longer decoded as the zero value. The provider keeps storing such a
  `null` as an empty string, `0` or `false`, so no existing state changes. The
  SDK's other breaking changes (removed log listing, dev keys and organization
  key methods, and pricing on `DedicatedDatabaseSpecificationList`) touch
  nothing the provider exposes

### Security

- Updated `grpc` to `v1.83.2`, `golang.org/x/net` to `v0.56.0`,
  `golang.org/x/text` to `v0.39.0` and `cloudflare/circl` to `v1.6.3`, and the
  Go directive to `1.26.6`, clearing ten vulnerabilities reachable from provider
  code. One of them, in grpc's HTTP/2 server, was reachable from `main.go`
- Built with Go `1.26.10`, which distrusts the compromised intermediate
  certificates in GO-2026-6809. Every TLS connection to Appwrite verifies its
  chain through the affected `crypto/x509` code

### Fixed

- Example configuration for `appwrite_storage_bucket` was not `terraform fmt`
  clean
- Updating an `appwrite_messaging_provider` whose `type` the provider does not
  support, such as one imported from a type added to Appwrite later, crashed
  the provider. It now fails with an error naming the type
- Errors reporting that a column is still being built are now recognised from
  Appwrite's structured error `type` rather than by matching the prose of the
  message, which silently turned a poll into a hard failure whenever the message
  was reworded
- `idle_timeout_minutes` on `appwrite_postgresql_database`,
  `appwrite_mysql_database` and `appwrite_mongo_database` is now validated as 5
  to 60 at plan time and documented as applying to shared-pool specifications
  only, no longer as `0` meaning always-on. The API has rejected values outside
  5 to 60 since before v2.0.0-beta.1 first shipped these resources, so no
  working configuration is broken
- `appwrite_tablesdb_column` of type `integer`, `bigint` or `float` created
  without `min`/`max` (or `float_min`/`float_max`) failed with "Provider
  produced inconsistent result after apply". Appwrite fills an omitted bound
  with the widest value the type allows and returns it, and the provider wrote
  that into the unset argument; the column was tainted and the next apply
  replaced it, deleting its data. A bound the configuration leaves out now stays
  null when the server reports that default
- Removing `min`/`max` (or `float_min`/`float_max`) from an
  `appwrite_tablesdb_column` left the old bound in place, because Appwrite keeps
  a bound an update omits, and the apply failed with "Provider produced
  inconsistent result after apply". The update now resets a removed bound to
  the type's widest value, the same as a column created without it
- `appwrite_tablesdb_row` rounded integers beyond 2^53 in `data` before sending
  them, so Appwrite stored a different number than the configuration (for
  example `9007199254740993` was written as `9007199254740992`), and the row was
  then tainted by an inconsistent result after apply. `data` is now sent with
  its numbers exactly as written, and integers read back keep every digit.
  `appwrite_documentsdb_document` and `appwrite_vectorsdb_document` already read
  such values back exactly but still rounded them on create and update; they
  now send them unchanged as well

## [2.0.0-beta.2] - 2026-08-19

A prerelease. Pin it exactly (`version = "2.0.0-beta.2"`); ordinary constraints
will not select it.

Still a beta rather than a release candidate: the DocumentsDB and VectorsDB
collection, index and document resources have not been exercised against a live
server, because the API key available for testing lacked the `collections.write`
scope. The database resources of both products, and everything in
`2.0.0-beta.1`, were verified live.

### Added

- DocumentsDB and VectorsDB support, backed by the `DocumentsDB` and `VectorsDB` SDK services added in `v7.2.0-rc.2`. The two products share one implementation because only the embedding dimension and typed attributes differ:
  - `appwrite_documentsdb` and `appwrite_vectorsdb` resources and data sources. Create waits for a dedicated backing to finish provisioning, so a collection is never created against a database that is still coming up
  - `appwrite_documentsdb_collection` and `appwrite_vectorsdb_collection` resources. `dimension` is required on VectorsDB and rejected at plan time on DocumentsDB; typed `attributes` are the reverse. Attributes are create-only, since the API has no route to alter one afterwards
  - `appwrite_documentsdb_index` and `appwrite_vectorsdb_index` resources. Indexes have no update route, so every argument forces replacement, and creation waits for the index to become available
  - `appwrite_documentsdb_document` and `appwrite_vectorsdb_document` resources for seed and reference records. Only the keys present in `data` are tracked, so fields written by an application do not show as drift
  - `appwrite_documentsdb_specifications` and `appwrite_vectorsdb_specifications` data sources. A deployment with no shared pool rejects a database created without a `specification`, so the available slugs are worth reading rather than guessing
- Authentication guidance on DocumentsDB and VectorsDB errors. Both products are gated behind the legacy Databases scopes (`collections.*`, `documents.*`) rather than the TablesDB ones (`tables.*`, `rows.*`), which is not derivable from their names and which the Appwrite Console does not always offer; the guidance names the scope and points at the project keys API

### Fixed

- `appwrite_documentsdb_index` and `appwrite_vectorsdb_index`: a created index is recorded in state before the availability wait, so a wait that times out or reports a failed build no longer leaves Terraform with no record of an index that exists
- Document bodies are held as raw JSON rather than decoded into `interface{}`, so an integer beyond 2^53 is no longer silently rounded and rewritten in state on each refresh
- The `appwrite_documentsdb` example sized its database from the PostgreSQL specifications catalogue; each product publishes its own

## [2.0.0-beta.1] - 2026-08-18

A prerelease. Pin it exactly (`version = "2.0.0-beta.1"`); ordinary constraints
will not select it.

### Added

- Dedicated database support, backed by the new `Postgresql`, `Mysql` and `Mongo` SDK services. Each engine gets its own resource and data source because Appwrite routes them separately and only some engines have a pooler or extensions:
  - `appwrite_postgresql_database`, `appwrite_mysql_database` and `appwrite_mongo_database` resources, covering provisioning, in-place resize, major version upgrade, replicas, point-in-time recovery, storage autoscaling, network allowlists, idle timeouts, maintenance windows and the SQL API. Create and update wait for the database to leave its transitional state, so dependent resources are never handed a half-built database
  - `appwrite_postgresql_backup_policy`, `appwrite_mysql_backup_policy` and `appwrite_mongo_backup_policy` resources for scheduled backups of a dedicated database
  - `appwrite_postgresql_backup_storage`, `appwrite_mysql_backup_storage` and `appwrite_mongo_backup_storage` resources for sending backups to a bucket you own. The API has no route to read this back, so drift is undetectable and the configuration cannot be imported; both limitations are documented on the resource
  - `appwrite_postgresql_branch`, `appwrite_mysql_branch` and `appwrite_mongo_branch` resources for branching a database. A branch with a `ttl` is reclaimed by the server on expiry, after which a refresh drops it from state
  - `appwrite_postgresql_pooler` and `appwrite_mysql_pooler` resources for connection pooling
  - `appwrite_postgresql_extension` resource for installing PostgreSQL extensions
  - `appwrite_postgresql_database`, `appwrite_mysql_database` and `appwrite_mongo_database` data sources
  - `appwrite_postgresql_databases`, `appwrite_mysql_databases` and `appwrite_mongo_databases` data sources for listing databases, with server-side query filtering. Connection credentials are omitted so a listing does not put every password into state
  - `appwrite_postgresql_specifications`, `appwrite_mysql_specifications` and `appwrite_mongo_specifications` data sources, so a compute slug can be selected from what the billing plan allows instead of hardcoded
  - `appwrite_postgresql_database_status`, `appwrite_mysql_database_status` and `appwrite_mongo_database_status` data sources reporting live health, replication, connection counts and storage volumes
  - `appwrite_postgresql_backups`, `appwrite_mysql_backups` and `appwrite_mongo_backups` data sources for finding a backup ID to restore from outside Terraform
  - `appwrite_postgresql_extensions` data source listing installed and available extensions
- DocumentsDB and VectorsDB support, backed by the `DocumentsDB` and `VectorsDB` SDK services added in `v7.2.0-rc.2`. The two products share one implementation because only the embedding dimension differs:
  - `appwrite_documentsdb` and `appwrite_vectorsdb` resources and data sources. Create waits for a dedicated backing to finish provisioning, so a collection is never created against a database that is still coming up
  - `appwrite_documentsdb_collection` and `appwrite_vectorsdb_collection` resources. `dimension` is required on VectorsDB and rejected at plan time on DocumentsDB, which has no such concept
  - `appwrite_documentsdb_index` and `appwrite_vectorsdb_index` resources. Indexes have no update route, so every argument forces replacement, and creation waits for the index to become available
  - `appwrite_documentsdb_document` and `appwrite_vectorsdb_document` resources for seed and reference records. Only the keys present in `data` are tracked, so fields written by an application do not show as drift
  - `appwrite_documentsdb_specifications` and `appwrite_vectorsdb_specifications` data sources. A deployment with no shared pool rejects a database created without a `specification`, so the available slugs are worth reading rather than guessing
- Provider-level `http_timeout_seconds` for tuning how long a single API response is waited for

### Changed

- Upgraded `sdk-for-go` to `v7.2.0-rc.2`
- **Breaking:** `appwrite_project_key` can no longer create keys. Appwrite removed the create-project-key endpoint so that a leaked API key cannot mint further keys and outlive its own revocation, and there is no server-side replacement. A plan that would create a key now fails with guidance to create it in the Console and `terraform import` it; read, update, delete and import are unaffected. The `secret` attribute is only populated for keys created before this change, since the API only returns a secret at creation time
- The default per-request HTTP timeout is now 120 seconds, raised from the SDK's 10. Some endpoints complete their work inline rather than asynchronously -- updating a connection pooler restarts the sidecar -- and timing out after the server has already applied a change made Terraform report a failure for work that succeeded

### Fixed

- `appwrite_tablesdb_column`: reading a column no longer fails against SDK v6.5.0 and later, where a JSON response body is `[]byte` rather than `string`
- Examples and documentation used `db-s-1vcpu-1gb` as the illustrative compute specification slug. The real slugs carry no `db-` prefix (`s-1vcpu-1gb` through `s-8vcpu-64gb`), so an example copied verbatim failed

## [1.8.0] - 2026-08-17

### Added

- `appwrite_project` resource for organization-scoped project provisioning
- `appwrite_project_key` resource for project API keys
- `appwrite_proxy_rule` resource for site and function custom domains
- Provider-level `organization_id` configuration with `APPWRITE_ORGANIZATION_ID` support
- Separate `organization_api_key` configuration with `APPWRITE_ORGANIZATION_API_KEY` support
- Resource-specific credential type validation and authentication guidance

## [1.7.1] - 2026-08-12

### Added

- Variable keys are validated at plan time, so a key that cannot become an environment variable fails before the apply

## [1.7.0] - 2026-07-17

### Changed

- Upgraded `sdk-for-go` to `v6.0.0`

### Fixed

- `appwrite_tablesdb_column`: `size` is no longer ignored for `type = "string"` — create/update call the string column endpoints again instead of the text endpoints, so columns materialize as `string(size)` (indexable) rather than unbounded TEXT ([#31](https://github.com/appwrite/terraform-provider-appwrite/issues/31))
- `appwrite_tablesdb_column`: the `X-Appwrite-Project` header is sent on raw column reads, which previously failed with `project_id_missing`

## [1.6.0] - 2026-06-04

### Changed

- Upgraded `go-sdk` to `v5.0.0`

## [1.5.0] - 2026-05-27

### Added

- Plan modifier for column default values

### Changed

- Documentation now mentions TablesDB version compatibility

## [1.4.0] - 2026-05-19

### Changed

- Upgraded `go-sdk` to `v4.0.0`

## [1.3.2] - 2026-05-11

### Added

- `bigint` column support

### Changed

- Upgraded `sdk-for-go` to `v3.1.0`

## [1.3.1] - 2026-05-08

### Fixed

- Populate column `type` from the API during resource import

## [1.3.0] - 2026-04-20

### Added

- Data sources for storage buckets, users, teams, functions, sites, topics, and webhooks
- Schema validators for deployment `source_type`, bucket `compression`, and function `name`/`runtime`
- User-Agent header (`terraform-provider-appwrite/<version>`) on all API calls
- Acceptance tests for function and site deployment resources and data sources
- `CHANGELOG.md`, `CONTRIBUTING.md`, `SECURITY.md`, and GitHub issue templates
- `CODEOWNERS` file and pull request template
- `golangci-lint` in CI pipeline
- Import support for function and site deployment resources

## [1.2.1] - 2026-04-17

### Fixed

- Index creation resource handling
- Duplicate example files removed from the repository

## [1.2.0] - 2026-04-17

### Changed

- Upgraded `go-sdk` to `v3.0.0` with webhook field renames

## [1.1.0] - 2026-04-17

### Added

- Deployment resources for sites and functions
- Documentation and examples for deployment resources

## [1.0.2] - 2026-04-17

### Changed

- Polished repository README

### Fixed

- Added `WaitForColumnAvailable` preventing column creation errors
- Error handling for self-hosted API limitations

## [1.0.1] - 2026-04-13

### Changed

- Refactored documentation

## [1.0.0] - 2026-04-11

### Added

- Resources for functions and sites with their respective variables
- Cleaned up documentation

## [0.0.8] - 2026-04-10

### Added

- In-place updates for resources

## [0.0.7] - 2026-04-10

### Added

- `storage_file`, `messaging_subscriber`, and `webhook` resources

## [0.0.6] - 2026-04-09

### Added

- `appwrite_auth_user` resource (name, email, phone, password, status, labels, verification)
- `appwrite_auth_team` resource (name, roles)
- `appwrite_backup_policy` resource (services, retention, schedule, resource targeting)
- `appwrite_tablesdb_row` resource (JSON data, permissions)
- Optional `id` on all resources — Appwrite auto-generates an ID when omitted
- Per-resource documentation templates with "See Also" sections
- Cross-resource examples (team-scoped messaging topics, backup policies tied to specific databases)

### Changed

- **Breaking:** Resources prefixed with their service category to support future database types:
  - `appwrite_database` → `appwrite_tablesdb`
  - `appwrite_table` → `appwrite_tablesdb_table`
  - `appwrite_column` → `appwrite_tablesdb_column`
  - `appwrite_index` → `appwrite_tablesdb_index`
  - `appwrite_bucket` → `appwrite_storage_bucket`
  - `appwrite_user` → `appwrite_auth_user`
  - `appwrite_team` → `appwrite_auth_team`
  - `data.appwrite_database` → `data.appwrite_tablesdb`

### Fixed

- User labels vanishing on create — provider now performs a final read after post-create updates

## [0.0.5] - 2026-04-09

### Added

- Appwrite auth `user` and `team` resources

## [0.0.4] - 2026-04-08

### Added

- Appwrite messaging `provider` and `topic` resources

## [0.0.3] - 2026-04-08

### Added

- Appwrite storage `bucket` resource

## [0.0.2] - 2026-04-08

### Fixed

- Automatic release process to the public Terraform registry

## [0.0.1] - 2026-04-08

### Added

- Initial release of the Appwrite Terraform Provider (supports Appwrite Cloud and Community Edition)
- Resources: `appwrite_database`, `appwrite_table`, `appwrite_column`, `appwrite_index`
- Column types: varchar, text, longtext, mediumtext, integer, float, boolean, enum, email, datetime, url, ip, point, line, polygon, relationship, string
- Index types: key, unique, and fulltext; automatically waits for columns to become available
- Data source: `appwrite_database`
- Provider configuration: `endpoint`, `project_id`, `api_key`, `self_signed` (with matching `APPWRITE_*` env vars)
- Import support for all resources
