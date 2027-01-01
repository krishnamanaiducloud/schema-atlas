# Changelog

## 0.1.3

Drain HTTP traffic on termination. Give a replacement endpoint time to stabilize. Select the default service account explicitly when disabling a managed account. Add an in-cluster rollout regression and capture very long browser histories in consecutive screenshots. Use a maintenance window for the initial upgrade from older binaries.

## 0.1.2

Add OIDC group mapping, local TOTP enrollment through Secrets, guarded database URIs, custom CA and client certificates. Add minimal, constrained and three-replica profiles. Read metadata without rewriting it. Reject corrupted files and invalid preference keys. Improve visible-value search, advisor evidence, offline feedback and external change tracking. See the upgrade and rollback precautions in the chart guide.

## 0.1.1

Serialize initial PostgreSQL table creation and seeding with a transaction-scoped advisory lock. Concurrent startup now uses one shared metadata row. Add a PostgreSQL concurrency and persistence regression test.

## 0.1.0

Initial separate SchemaAtlas portal with read-only adapters, masked samples, query-plan review, browser sessions, audit history, a single-instance PVC profile and multiple replicas backed by shared PostgreSQL metadata. Mongo Portal remains unchanged.
