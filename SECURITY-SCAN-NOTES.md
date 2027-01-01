# Security scan notes

The local Linux amd64 candidate built on December 31, 2026 has manifest digest `sha256:5d7638c33288bb6041797eb9379102c08f522882f5d72a9fadfa797464e75d8f`. Trivy and Grype reported zero image vulnerability matches using the local databases dated December 31. Syft generated a CycloneDX SBOM. No vulnerability or misconfiguration suppression was added.

**KSV-0125 · Medium · open, unsuppressed.** Trivy flags the chart deployment because docker.io/mohankrishna999/schema-atlas is outside its default list of trusted registries. This is a workload sourcing policy, independent of package CVE counts. The chart identifies the actual Docker Hub repository. The publishing account matched mohankrishna999 during release preparation. Account ownership alone does not establish cluster trust.

The expected production image digest is recorded above. Compare the registry digest with the release evidence and verify the Cosign signature using a separately trusted copy of cosign.pub. Its public key DER SHA-256 fingerprint is 58B25BCD190E2D6905DCCA4B012EAB6F4B8903FFEE044FB5266FBDC5296379D1. Pin the verified digest with image.digest, or use an approved internal mirror after checking the destination digest. Follow the cluster operator’s admission policy. No registry exemption, skip rule or scanner suppression is included. Signing does not clear this static rule.

The initial scratch Dockerfile lacked a health check. It now executes the built-in health command. Resources use the Helm release namespace. Install in a non-default namespace. Restrict API and database access through separate credentials and egress controls.

These results cover the portal image and the reviewed source snapshot. They do not establish the security of external databases, example lab images, platform components or a future public artifact. Check the security report for the exact published version on Artifact Hub independently.
