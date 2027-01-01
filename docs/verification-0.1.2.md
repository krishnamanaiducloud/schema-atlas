# SchemaAtlas 0.1.2 · HA advisory and verification results

January 1, 2027 · **Failed the continuous-read rollout test.** The image and chart are signed, and standalone and steady-state HA smoke tests passed. Avoid rolling live traffic between 0.1.2 pods without a maintenance window or separate traffic management.

During a Helm configuration upgrade and rollback in a two-worker Kind cluster, the in-cluster HTTPS client observed four failed connections in 116 read attempts. The same session worked afterward. Zero container restarts did not imply uninterrupted traffic. The original server stopped on termination while clients could still be routed to its old endpoint. Version 0.1.3 introduces readiness withdrawal, a drain interval, bounded HTTP shutdown and a stabilization window. Older pods cannot inherit a shutdown handler from the new binary. Treat the first upgrade from these versions as maintenance.

When disabling a chart-managed service account in 0.1.2, explicitly set `serviceAccount.create=false` and name the intended existing account in `serviceAccount.name`. Omitting both settings during a Helm 3 upgrade left one Deployment referencing the removed account. Supplying the existing account explicitly passed in Helm 3 and 4. Preserve other deployment overlays during upgrades.

The anonymous Helm 3 and 4 tests covered three fresh single and three fresh HA installations with nine ready portal pods and zero restarts at inspection. Chromium exercised all 13 tabs on desktop and mobile layouts in both configurations. The long audit history was captured in tiles after a single bitmap exceeded the browser limit. Six local database protocols, login and authorization checks, session failover, MongoDB primary election and Secret rotation passed.

Public image and chart signatures verified against the release public key. Trivy and Grype found no image vulnerabilities at scan time. KSV-0125 remains a separate unsuppressed Medium registry trust policy finding. No claim of universal availability or hosted provider qualification is made.
