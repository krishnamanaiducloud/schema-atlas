# SchemaAtlas — Unified Database Portal

**Version 0.1.3** · Linux amd64. This project is independent of Mongo Portal and of all database vendors. Mongo Portal remains supported separately. No existing endpoint, chart or data needs to move.

SchemaAtlas discovers approved databases, inspects collections and tables, samples masked records and explains a restricted set of reads. Every database session should use a dedicated read-only identity. Database mutations, DDL and automatic tuning are unavailable for every role. See [security and privacy](docs/security.md) before connecting any database.

## Install the Helm chart

Use the commands below after publication. For a local candidate, use [the isolated Kind procedure](docs/kind.md). Check the version and verification scope in [the certification record](docs/certification.md).

Prepare the namespace, identity and TLS Secrets as described in the [installation guide](charts/schema-atlas/README.md). Add only approved read-only targets. A default install has no credentials or database fixtures.

```bash
helm upgrade --install schema-atlas oci://ghcr.io/krishnamanaiducloud/schema-atlas \
  --version 0.1.3 --namespace schema-atlas --wait --timeout 5m
```

Choose single-instance, HA, external or synthetic profiles in the [chart guide](charts/schema-atlas/README.md). See [the verification record](docs/certification.md) for the exact test scope.

## Start here

- [Install the Helm chart](charts/schema-atlas/README.md) for a single replica, multiple replicas or a customer-managed database.
- [Run a synthetic Kind environment](docs/kind.md). The isolated demo includes a three-member MongoDB replica set, PostgreSQL, Redis and MariaDB. It uses no customer data.
- [Operate, upgrade and recover the portal](docs/operations.md).
- [Implement a new adapter](docs/adapters.md) and [review test evidence](docs/certification.md).
- [Coexist with Mongo Portal](docs/migration.md).

## Explore

1. Start at **Overview**. Select a metric to see its data source. Unknown means no supported observation. Click **Refresh** for a new inventory. This is an on-demand console, not a continuous monitoring agent.
2. Use **Connections** to test targets. Administrators can activate preapproved entries, change their display environment or disable them. Infrastructure changes require reviewed values and Secret references.
3. Pick a database and object. Browse fields and indexes, search masked results, sort a bounded sample or star the object. The URL stores a view and object identifier, never a command or credential.
4. **Query console** supports a small engine-specific grammar. See the examples below. **Explain** never applies a database change. The saved default template and favorites are private to the account.
5. **Performance advisor** shows observed problems and review steps. Check estimated plans and selectivity before acting. Dismissals and 24-hour snoozes require a reason. **Slow queries** measures elapsed portal reads including connection setup. **Audit log** has a bounded event count and age. It omits input literals and result values.

| Engine | Supported example | Boundary |
|---|---|---|
| PostgreSQL | `SELECT * FROM orders WHERE region = 'West'` | Public base tables, parameterized equality, read-only transaction |
| MariaDB or MySQL driver | `SELECT * FROM inventory WHERE location = 'West'` | Current database, bounded base table reads |
| MongoDB | `[{"$match":{"region":"West"}}]` | One scalar-equality match stage, no pipeline writes |
| Redis or Valkey driver | `SCAN demo:*` | One configured key prefix, DB 0, no cache values or arbitrary commands |

A sample contains at most the configured row ceiling. The search and sort controls operate within it. JSON exports re-read the same bounded selection, excluding pagination. Concurrent changes can affect the result. Cache SCAN is not a consistent snapshot. Database permissions and independent data classification are still required.

## Build and validate

Use Go 1.27.5, Docker, Python with PyYAML, Helm 3 and Helm 4. The browser matrix uses Playwright Chromium. Use isolated test infrastructure only.

```sh
go mod verify
go test -race ./...
go vet ./...
python3 tests/profiles.py
docker build --platform linux/amd64 --provenance=false -t local/schema-atlas:release-check .
```

The production Dockerfile builds a static executable with embedded UI assets. Its scratch runtime contains the executable and public CA bundle. Kubernetes authentication is not required by the portal. It has no shell and runs non-root with an immutable root filesystem.

## Availability

Starting with 0.1.3, a terminating pod fails readiness and keeps accepting traffic for six seconds while Kubernetes propagates endpoint changes. The HTTP server then allows active handlers up to 25 seconds to finish, inside the chart’s 40-second grace period. HA requires a replacement to remain ready for five seconds before continuing. Separate workers can roll one replica at a time. Single-instance storage still uses Recreate and has an interruption.

**First upgrade from 0.1.2 or earlier** — Older binaries stop immediately. Schedule a maintenance window or shift traffic to a parallel, independently verified deployment. Rolling back to those versions reintroduces the old behavior. Preserve your reviewed overlays, especially the metadata Secret, security IDs, claim and service account. To move from a managed account to an existing account, set `serviceAccount.create=false` and `serviceAccount.name` to the existing account. When unnamed, 0.1.3 explicitly selects the namespace default with API token mounting disabled. Verify both replicas and run a read before proceeding.


Single mode uses a private directory on a retained PVC with Recreate. HA uses shared PostgreSQL metadata and separate workers. A second portal replica cannot protect a single metadata database from loss. Use a managed PostgreSQL writer with tested promotion, TLS and backups. Starting with 0.1.1, both replicas can initialize an empty metadata schema directly. A transaction-scoped PostgreSQL advisory lock serializes bootstrap. See the [operator guide](docs/operations.md) for prerequisites and troubleshooting.


### PostgreSQL initialization regression

Use an isolated test database with permission to create schemas. Supply a dedicated connection URL through the SCHEMA_ATLAS_TEST_DATABASE_URL environment variable using your secret manager. Run `go test -race -count=10 -run '^TestPostgresConcurrentBootstrap$' .` and verify the test ran without skips. Each iteration creates a unique schema, starts 12 stores concurrently, checks that all updates persist across a reopen and removes the test schema. The normal unit suite skips this integration test when no test connection is configured.

## Identity and advisor workflows

See [SSO, administrator-managed local MFA, Secret-backed URIs and cloud limits](charts/schema-atlas/README.md#identity-and-connection-settings). Local accounts can enroll in stages. Enforce complete enrollment with `auth.requireTOTP=true`. The Performance Advisor only records decisions. Operators can record an external DBA change and compare observed read times on the same fingerprint. Measurements include connection setup and cannot prove causality.
