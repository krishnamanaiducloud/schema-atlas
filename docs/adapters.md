# Database adapters

## Connection checklist for 0.1.2

1. Register the database host, port, schema or database, reader Secret and mask list in a reviewed values overlay. The Secret holds separate username and password keys or one URI when the target sets `uri: true`. See the [scheme and certificate matrix](../charts/schema-atlas/README.md#identity-and-connection-settings).
2. Keep the host and database identical in the Secret and the registration. For public targets require TLS and explicit approved address ranges. Verify DNS, server SAN, CA and reader grants from the deployment network. Set a server-side statement timeout. Enable client certificates only after provisioning both certificate and key.
3. Test the handshake, refresh the inventory, compare a bounded read and a masked export against known counts and inspect audit results. During rotation retain the old identity until every replica accepts the replacement. A changed Secret may take more than a minute to reach a pod. Never log a connection URI.
4. PostgreSQL, MySQL and MariaDB expose approved tables. MongoDB exposes collections. Redis and Valkey expose bounded key metadata in database 0. Cache values remain unavailable. Query examples in the portal reflect the driver. Use the relevant native database tools for administration, backup and recovery.

See the [test matrix](certification.md) for unsupported providers and the exact limits of the six protocol tests.

## Adding a database adapter

The portal uses a Go registry. The registry exposes driver capabilities, operating instructions and an example through authenticated state. Core handlers own identity, connection lookup, audit, deadlines and exports. A driver owns its query grammar and the mapping from native data to the shared report.

## Contract

| Operation | Required behavior |
|---|---|
| Register | Register a unique engine ID with a dial function, a list of implemented capabilities, an example and help. Never register write capability for read-only code. |
| Test | Use the provided context and a real protocol handshake. Reject invalid credentials and untrusted certificates. |
| Discover | Return accessible objects, fields, keys, sizes, owner, estimated row counts, members, health metrics, roles and backup indicators when available. Unknown counts and bytes use -1. Absence of data must not be turned into zero. |
| Read | Validate the dialect before network execution. Build a bounded native operation. Enforce a database-side read-only identity, timeout and size limits. Explain must avoid running the statement. Return a filtered summary, never raw plans containing filter values. |
| Finish | Mask rows before search, ordering, paging and export. Preserve the distinction between unavailable, empty and rejected results. |
| Close | Release all connections and cursors on success, cancellation and errors. |

## Proof by extension

The MariaDB addition uses `internal/adapter/mysql.go`. It registers two compatible wire protocols. MariaDB was tested in both main profiles. MySQL was tested separately against a native server. The adapter builds parameterized reads within a read-only transaction and discovers table columns and indexes through information_schema. It reuses the restricted SELECT grammar from postgres.go.

The extension touched the driver module, Go dependency files, the type enumeration in charts/schema-atlas/values.schema.json, the demo connection in profiles/demo.yaml, lab/maria.py, lab/windows.py and the dataset assertions in tests/browser.py. The settings page removed two previously planned labels. No new HTTP endpoint, metadata table, query editor or results component was needed. The generic tests in internal/adapter/adapter_test.go automatically discover the additional registrations. A new engine also needs its capability description and an updated evidence record.

```yaml
- id: inventory
  type: mariadb
  host: mariadb.data.svc
  port: 3306
  database: synthetic
  secret: inventory-reader
  environment: Acceptance
  tls: true
  mask: [email]
```

Use a separate SELECT-only identity. Check read-only transactions, a representative filtered read and an estimated plan. The isolated fixture used 30 inventory rows. Filtering for West produced 15 masked rows. This fixture has no vendor production data.

## Conformance checklist

1. Add the driver module. Register it through init and update the schema enum. Add a profile showing real option names. Reject invalid fields at startup.
2. Run `go test -race ./...` and `go vet ./...`. The common kit exercises invalid requests, a refused endpoint, row ceilings, redaction, pagination, sort and an oversized value. Add provider-specific protocol fixtures for permission failures, invalid certificates, authentication, timeouts, cancellation and cursor semantics.
3. Add an isolated least-privilege synthetic service. Compare discovery and exported rows against native counts, check stale/empty/error behavior, then exercise both deployment profiles and all browser roles. Test the negative paths on that engine. A compatible driver or a simulated failure does not establish native interoperability.
4. Add a manifest test, image SBOM and scan evidence. Label the achieved verification level. Keep unsupported capabilities unavailable with a reason.

See [certification](certification.md) for live versus pending coverage.
