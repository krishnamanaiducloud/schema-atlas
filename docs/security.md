# Authentication and safety model

## Authorization

| Operation | Viewer | Operator | Admin |
|---|---|---|---|
| Discover, sample masked data, run bounded reads and inspect supported plans | Yes | Yes | Yes |
| Manage own favorites, templates and theme | Yes | Yes | Yes |
| View audit | Own events | All | All |
| Export filtered JSON and audit history | No | Yes | Yes |
| Dismiss, snooze, reopen or record an external change for a finding | No | Yes | Yes |
| Activate approved targets, edit environment or disable a connection | No | No | Yes |
| Read Secret values, change host credentials, execute arbitrary SQL, write to a source or apply DDL | No | No | No |

Roles are enforced on the API. A connection can be activated by an administrator only after its endpoint and Secret reference have been registered through Helm. Users cannot supply arbitrary database destinations. There is no database write adapter in this release. A future write implementation would require independent connection permission, explicit user authorization, confirmation, durable idempotency, audit and tested rollback.

Use separate releases for populations needing different data entitlements. All authorized users in one release can browse its active targets. A viewer can read masked records and could manually copy them. Blocking export is not data loss prevention.

## Boundaries

Passwords are verified with bcrypt. The server stores a digest of each random browser session identifier and an independent CSRF nonce. Cookies are HTTP-only, SameSite Strict and Secure on TLS. Mutations require same-origin JSON and an application header. Authenticated actions require the session nonce. There is no credentialed cross-origin access. Five failed attempts per account or sixty total login attempts in a rolling minute trigger throttling. Production requires TLS at the portal and external targets. Use a PostgreSQL metadata URL with sslmode=verify-full. The test namespace uses unencrypted internal database connections and a pinned local browser certificate.

The registry exposes query examples and declared capabilities. Read builders bind scalar filters or use driver BSON. They disallow arbitrary statements, JavaScript, multi-stage writes and transactions supplied by users. PostgreSQL uses an estimated-plan threshold and a read-only transaction. MongoDB guards large unindexed equality scans. Raw planner payloads, query literals and query results are excluded from audit records. JSON output is capped at 1 MiB for the result, with per-record checks. Size checks occur after driver decoding. Enforce server-side quotas as a second boundary.

Name-based masking covers common sensitive names and explicitly configured fields. Complex objects are hidden. Cache values are never returned. Key names, database identifiers, non-masked scalars, role names and user-entered review reasons may still be sensitive. Review naming conventions, avoid secrets in review text and restrict source views before connecting a real system. Secrets must be scoped to the expected mount and rotated through the operator process.

Audit records are retained within the configured record and day ceilings. They are operational history, not tamper-proof external compliance logs. Protect metadata backups and restrict direct access to the writer. External TLS ingress must use HTTPS upstreams and preserve the original Host. Deny unneeded egress with an enforcing CNI.

## Release controls

Run Go tests and vet, dependency checks, redacted secret scanning, SBOM generation and both image scanners on the exact candidate. Preserve unresolved findings and metadata. No suppression files are used. Require public digest signatures, anonymous pulls, install and browser evidence, a matching chart values schema and an Artifact Hub security report before declaring a public release. The local candidate has no public release or official status.

## Identity and recovery

Require TOTP for all local accounts after staged enrollment by enabling auth.requireTOTP. A user with a seed must present a code even during migration. For lost devices, verify identity out of band, rotate both the hash and seed, and verify old-session rejection on every replica. Removing a factor requires an administrator to update the Secret and a policy that permits unenrolled users. The portal consumes existing Kubernetes Secrets. Administrators reset credentials by rotating the Secret. The browser never receives the seed. Login codes cannot be reused within their time step. With OIDC enabled, state and PKCE data expire after five minutes and are bound to an HTTP-only, Secure, SameSite Lax flow cookie. The session cookie remains Strict. Unmapped users are denied. Local login can be disabled. Protect metadata storage and restrict identity Secret read access. See [the deployment guide](../charts/schema-atlas/README.md#identity-and-connection-settings).
