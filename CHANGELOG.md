# Changelog

## 0.1.1

Serialize initial PostgreSQL table creation and seeding with a transaction-scoped advisory lock. Concurrent startup now uses one shared metadata row. Add a PostgreSQL concurrency and persistence regression test.

## 0.1.0

Initial separate SchemaAtlas portal with read-only adapters, masked samples, query-plan review, browser sessions, audit history, a single-instance PVC profile and multiple replicas backed by shared PostgreSQL metadata. Mongo Portal remains unchanged.
