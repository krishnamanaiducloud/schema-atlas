# SchemaAtlas 0.2.0-dev.2 · development checks

**NOT CERTIFIED** · December 31, 2026. This is a separate local development worktree based on the 0.1.1 patch. No registry release, signature, Artifact Hub listing or live cloud certification is claimed for this build.

| Area | Evidence |
|---|---|
| Identity | A local TLS mock issuer exercised discovery, PKCE, signed tokens, nonce mismatch, MFA claim denial, group mapping, unmapped users, disabled local login, callback replay, logout and provider unavailability. Local TOTP tested missing, accepted and reused codes. |
| Shared sessions | Sign-in and callback ran against separate PostgreSQL pools on an isolated schema. The first store read the resulting session. This tests the handlers with mock claims. A browser redirect to a live provider and live tenant outage tests remain outstanding. |
| Database URIs | Synthetic PostgreSQL, MariaDB, MongoDB and Redis URIs were mounted through Secrets on an isolated Kind release. MySQL, Valkey and MongoDB SRV URI parsing passed unit tests. No managed provider was contacted. |
| UI and roles | 13 views each on desktop and mobile. 230 synthetic records or keys per pass. Zero unexpected browser or HTTP errors. Secure cookies, CSRF, role restrictions, limits, denied mutations, logout, throttling and session expiry passed. |
| Negative tests | Incorrect database credentials, TLS mismatch and unavailable service returned bounded diagnostics. The single-instance PVC preserved preferences through a Helm upgrade and rollback. |
| Packaging | 232 Helm profile checks and 18 identity and destination-policy render checks across Helm 3 and 4. Go race suite, vet and vulnerability checks passed. |
| Scans | Trivy and Grype found zero image vulnerabilities. Syft generated a CycloneDX SBOM. Gitleaks reported zero. KSV-0125 remains open and unsuppressed. |
| Outstanding | Live Okta and other IdPs, SAML, provider-specific IAM, cloud endpoint and certificate rotation trials, managed writer failover, public package verification and all certification gates remain open. |

See [the chart configuration](../charts/schema-atlas/README.md#identity-and-connection-settings) for supported URI forms, TLS, local MFA, and group mapping. The local test releases were removed. The chart retained their PVCs. The existing 0.1.1 installations remain separate.
