# SchemaAtlas operator runbook

## Before installation

Read the [chart guide](../charts/schema-atlas/README.md). Use an isolated namespace, a reviewed host allowlist and least-privilege database readers. Prepare a TLS certificate with the portal hostname in its SANs. Use an external secrets controller or a restricted Kubernetes Secret workflow. Test DNS, certificate trust and access from the target namespace. Never pass passwords through Helm, shell arguments or logs.

An identity Secret named atlas-users must mount users.json when local login is enabled, including an individual TOTP seed for each enrolled account, and client-secret for OIDC. Its JSON object maps lowercase account IDs to Role and Hash. Hash is a bcrypt verifier with cost 10 through 14. Use individual accounts. Rotate the demo identities before any use beyond the isolated fixture lab. Disable access to the Kubernetes API from portal pods, restrict exec privileges and encrypt Kubernetes Secrets at rest.

## Scaling and upgrades

Starting with 0.1.3, a terminating pod fails readiness and keeps accepting traffic for six seconds while Kubernetes propagates endpoint changes. The HTTP server then allows active handlers up to 25 seconds to finish, inside the chart’s 40-second grace period. HA requires a replacement to remain ready for five seconds before continuing. Separate workers can roll one replica at a time. Single-instance storage still uses Recreate and has an interruption.

**First upgrade from 0.1.2 or earlier** — Older binaries stop immediately. Schedule a maintenance window or shift traffic to a parallel, independently verified deployment. Rolling back to those versions reintroduces the old behavior. Preserve your reviewed overlays, especially the metadata Secret, security IDs, claim and service account. To move from a managed account to an existing account, set `serviceAccount.create=false` and `serviceAccount.name` to the existing account. When unnamed, 0.1.3 explicitly selects the namespace default with API token mounting disabled. Verify both replicas and run a read before proceeding.


- Record the release revision, exact image digest, chart checksum, Secret revision identifiers and a tested restore point. Compare rendered Services, PVCs, TLS and egress before changing anything.
- Single mode serializes metadata changes to state.json with replace-by-rename. It uses one writer. Keep the original identity and claim. Never mount it read-write in multiple portal replicas.
- HA requires the atlas-metadata Secret and a reachable writer. The app owns portal_state in its own database. Each state change is serialized by a row lock. There is no dependency on browser affinity. This is a small-installation design. Benchmark audit volume and lock contention before scaling.
- HA has a minimum available count of one and a zero-surge rollout when strict worker separation is selected. Supply at least one eligible worker per replica. Wait for rollout status and check **all** ready pods and distinct workers. A Helm return alone can precede full readiness.
- Upgrade with the same reviewed overlays, then compare visible counts, role checks and browser sessions across workers. Use Helm history and rollback for compatible application-only reversions. Restore data separately after a schema incompatibility. Back up before switching profiles. Changing the metadata Secret does not automatically migrate a file-based state.
- For a file-to-PostgreSQL migration, stop browser access and quiesce the single writer. Snapshot the volume, validate the state JSON and strip Sessions and Failures. In a separate installation initialize an empty portal database, stop its writers, import only reviewed compatible preferences and audit history in a transaction, compare counts and run authorization tests. Preserve the original namespace, claim and backup until accepted. This cross-store procedure is unverified and requires a staged rehearsal.

## Backup and recovery

For single mode use a consistent CSI snapshot or encrypted offline volume copy. Preserve file owner and access mode. Restore to a new claim offline. Clear sessions and failure counters before reopening the portal. For PostgreSQL use an encrypted logical backup or managed point-in-time snapshots. Restore into a separate database with the same schema. Clear session and failure maps inside a transaction, verify account mappings, preferences and audit counts, then redirect the writer only after acceptance.

Back up connected databases using their native operators. SchemaAtlas has no database administration credential. The lab scripts exercise pg_dump and psql, mongodump and mongorestore, Redis RDB recovery into a socket-only process and a MariaDB logical dump. Check the restored data and indexes. Document actual RPO and RTO from your own recovery drills. Never represent an unobserved production backup as verified.

## Rotation

1. Create a new read-only identity with equivalent scoped grants. Publish a new Secret version through the secret manager.
2. Wait for projected-volume refresh on every node. Test discovery and a masked sample through each replica. Retire the old identity only after verification. A failed test requires restoring the previous Secret version or grants.
3. For a portal account, replace the verifier or remove the account. The session generation includes role and verifier, invalidating old cookies once each pod sees the change. Do not rely on instantaneous projected-volume updates.
4. Roll the Deployment for server certificates, CA trust changes and PostgreSQL metadata credentials. Keep both credential versions valid until the rollout and browser checks pass. The lab certificate lifetime is 30 days.

## Troubleshooting

| Symptom | Investigation |
|---|---|
| 401 or 429 | Check absolute expiry, Secret projection and failed login counts. Pause for the one-minute throttle window. |
| 403 | Verify role, same-origin access and CSRF. Database write operations are disabled. |
| 409 | Check whether the target has been activated or disabled by an administrator. |
| 502 or 504 | Check DNS, CA trust, credential validity, grants, driver timeouts, primary election and blocking transactions. Never paste a connection URI in a ticket. |
| Pending pods | Check anti-affinity, available nodes, claim binding and allowed UID range. |
| Unavailable after pod replacement | Check both ready endpoints, local forwarder and exact browser URL. Use the multi-pod relay for the lab. |
| Unknown metrics | Check adapter capability and telemetry grants. Avoid increasing broad database privileges merely to populate a tile. |
| Stale tab | Refresh inventory. Browser state is a point-in-time observation. |

## PostgreSQL bootstrap and rolling upgrades

All HA replicas must target the same database and schema through the writable PostgreSQL endpoint. The metadata role requires table creation and read/write access in that schema and execution of pg_catalog.pg_advisory_xact_lock(bigint). These permissions apply only to portal metadata. Keep monitored databases read-only.

Starting in 0.1.1, a read-committed transaction takes a stable database-local advisory lock, creates portal_state when absent and seeds row 1 only when missing. Commit or rollback releases the lock. The session pool does not retain the lock. Updates use row locks. Version 0.1.2 reads a snapshot without rewriting the row. The initialization deadline remains eight seconds.

If initialization times out, inspect metadata connectivity, grants and lock waits in pg_stat_activity and pg_locks. Avoid deleting portal_state, terminating unrelated sessions or removing PVCs. When upgrading an existing installation, retain the same Secret and metadata schema and verify a backup first. For a new schema, ensure all initializers run 0.1.1 or later. An older binary will not participate in the lock.

See [the identity and URI guide](../charts/schema-atlas/README.md#identity-and-connection-settings) before enabling SSO or mandatory TOTP. Verify Secret projection on every replica. When rotating database credentials, keep both versions valid during propagation. Before a rollback to a version without MFA, isolate access and revoke all sessions. Restore the intended identity policy before reopening traffic.

## Writer failover and recovery

Before planned maintenance verify current backups, the target recovery point, replication health and standby replay. Quiesce writers and fence the former primary before promoting a standby. Confirm that exactly one server accepts writes, route the existing writer endpoint to it and test a pre-existing session, a masked query and a preference update. Rebuild the former primary as a standby before allowing it to rejoin. Use your database operator for automatic failover, retention and PITR. The local promotion drill used manual fencing and a caught-up standby.

For a damaged single-instance store, stop the writer and preserve the original volume. Restore a known-good copy to a separate claim, validate ownership and permissions, attach the claim through persistence.existingClaim and test login and saved views before reopening access. A kept PVC survives uninstall. Deleting it may destroy all metadata. Preserve the backup independently of the cluster.
