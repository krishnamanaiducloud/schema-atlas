# SchemaAtlas 0.1.1 · Certified for the tested Kind profiles

December 31, 2026 · Linux amd64 · One WSL2 Kind cluster with two workers. This report distinguishes staged release tests from public registry and Artifact Hub verification. See the [0.1.0 incident and prior evidence](verification-0.1.0.md) for the original failure.

## Release artifacts

| Item | Identity |
|---|---|
| Application, Helm chart, appVersion and image tag | 0.1.1 |
| Docker Hub image | `docker.io/mohankrishna999/schema-atlas` |
| Image manifest | `sha256:afd296b0a519041296b8b10c1310d4cba495d51a98aeafe5df3f081c92f99480` |
| Helm chart | `oci://ghcr.io/krishnamanaiducloud/schema-atlas` |
| OCI chart manifest | `sha256:35226f8236dc52f80a1a46c36eaf3c08989eb5cf1be4afbdba594a7609a682df` |
| Chart archive SHA-256 | `3a17436c006642663f0e07579c9a4f4b95b6f247acecf3539332eb12bbc8866d` |

## Concurrent initialization

The regression test reproduced PostgreSQL SQLSTATE 23505 on pg_type_typname_nsp_index using the old bootstrap. Version 0.1.1 acquires a transaction-level advisory lock before table creation and row seeding. Each waiting initializer reads a fresh snapshot after acquiring the lock. Existing metadata is preserved.

- Ten isolated PostgreSQL schemas passed with twelve concurrent initializers each. All 120 updates persisted after reopening and each schema contained exactly one metadata row.
- Three fresh single-instance installations each started with a separate PVC. All three pods were ready with zero restarts.
- Three fresh two-replica installations each started both pods directly on an empty PostgreSQL schema. All six pods were ready on separate workers within each trial, with zero restarts. No staged scaling or pre-created tables were used.
- The startup checks verified the image configuration digest and called the built-in health command after rollout. The existing lab installations were also upgraded from 0.1.0.

## Regression and security checks

| Check | Result |
|---|---|
| Go | Race-enabled tests passed, including 18 adapter subtests. Vet and module verification passed. The PostgreSQL integration test ran separately. |
| Helm 3 and 4 | 232 profile, lint, rendering and rejection checks passed. Both staged profiles installed from the packaged chart. |
| Browser | Desktop and mobile on single and HA, 13 views per pass. All 52 view checks passed with 230 synthetic records or keys per pass and no unexpected HTTP or browser errors. |
| Access and state | TLS, cookies, role checks, denied mutations, CSRF, masking, login throttling, expiry, logout, navigation, empty and stale states passed. |
| Failover | The same session and read worked on the second worker after pod replacement. MongoDB elected a new primary and returned all 36 expected customers. |
| Recovery | PostgreSQL data and metadata, MariaDB, MongoDB and Redis restore drills passed. Reader revocation, query deadlines, TLS mismatch, wrong credentials, unavailable targets and PVC upgrade/rollback passed. |
| Additional adapters | Native MySQL and Valkey browser checks passed with 24 synthetic records each. |
| Security | Trivy and Grype found zero image vulnerabilities in the staged artifact. govulncheck found none. Gitleaks found no leaks. Syft generated a CycloneDX SBOM. [KSV-0125](../SECURITY-SCAN-NOTES.md) remains an unsuppressed Medium registry-policy finding. |

## Public verification gates

The [published release](https://github.com/krishnamanaiducloud/schema-atlas/releases/tag/0.1.1) matches the image and chart digests above. Both Cosign signatures verified anonymously with the published key. Helm 3 and 4 pulled identical archives. Three fresh single and three fresh HA installs yielded nine ready pods with zero restarts. All 52 desktop and mobile checks, both authentication suites and session failover passed. Trivy and Grype each reported zero image vulnerabilities.

[Artifact Hub 0.1.1](https://artifacthub.io/packages/helm/schema-atlas/schema-atlas/0.1.1) · Verified Publisher and Signed confirmed. The README and [values schema](https://artifacthub.io/api/v1/packages/786cd4be-d8b9-4693-8209-4a5418508d4f/0.1.1/values-schema) match the published chart. The [Trivy report](https://artifacthub.io/api/v1/packages/786cd4be-d8b9-4693-8209-4a5418508d4f/0.1.1/security-report) matches the signed image digest and reports zero vulnerabilities across all severities. The image was not whitelisted. Scan completed on December 31, 2026 at 23:15 CST.

Repository ID `6fcd9930-210e-43ff-a702-b5b22ddd2fba`. Scanning enabled. Anonymous readback of `ghcr.io/krishnamanaiducloud/schema-atlas:artifacthub.io` matched the published metadata at `sha256:68bdbb3d18fb2c2f21aa256f89c565d6b478ffb3853da374dd26b0c76ded11c8`.

This evidence covers the portal and synthetic test data. The lab uses a single PostgreSQL writer. Database writer failover, live cloud and OpenShift deployments, multi-zone resilience and production CA rotation are outside this test scope. See the [adapter boundaries and remaining product limits](verification-0.1.0.md#adapter-truth-table).
