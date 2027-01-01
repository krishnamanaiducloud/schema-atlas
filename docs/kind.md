# Synthetic Kind lab

The demo uses a dedicated namespace. Never run lab scripts against production, a shared namespace or an existing Mongo Portal release. The bundled manifests in lab/databases.py target a disposable fixture environment. They create dedicated credentials, PVCs, four database services and a three-member MongoDB replica set. The dashboard and the databases have separate lifecycles.

## Reproduce on the prepared Kind host

Use a two-worker Kind cluster with dynamic RWO volumes. The tested host has the lab-only images atlas-lab/postgres:r1 and atlas-lab/redis:r1 loaded in containerd, and mongo:8.0 and mariadb:lts loaded for amd64. These local aliases are prerequisites, not public packages. Review each upstream image before using another host. Confirm that PostgreSQL runs as UID 70, MongoDB and MariaDB as UID 999, and Redis supports ACL files. Account creation uses Python 3, bcrypt and cryptography. Helm checks also require PyYAML.

Run the following in Bash from the project root with the intended isolated kubeconfig selected. Use a new namespace for a new lab. Do not reprovision an existing one.

```bash
set -eu
export LAB_CONTEXT=kind-your-lab LAB_NAMESPACE=schema-atlas-demo
kubectl --context "$LAB_CONTEXT" get nodes
kubectl --context "$LAB_CONTEXT" create namespace "$LAB_NAMESPACE"
kubectl --context "$LAB_CONTEXT" label namespace "$LAB_NAMESPACE" pod-security.kubernetes.io/enforce=restricted
docker build --platform linux/amd64 --provenance=false -t local/schema-atlas:release-check .
kind load docker-image --name "${LAB_CONTEXT#kind-}" local/schema-atlas:release-check
python3 lab/databases.py create
python3 lab/databases.py seed
python3 lab/maria.py
python3 lab/identity.py
for size in single ha; do
  helm3 upgrade --install "atlas-$size" charts/schema-atlas \
    --kube-context "$LAB_CONTEXT" --namespace "$LAB_NAMESPACE" \
    -f profiles/demo.yaml -f "profiles/$size.yaml" \
    --set image.repository=local/schema-atlas,image.tag=release-check,image.pullPolicy=Never \
    --wait --timeout 5m
  kubectl --context "$LAB_CONTEXT" -n "$LAB_NAMESPACE" rollout status deployment/atlas-"$size"
done
python3 lab/access.py
```

The access process listens on IPv4 loopback. It checks ready pods, forwards TLS bytes and keeps credentials inside the browser and Kubernetes. HTTPS on port 18186 goes to the two-replica service’s ready pods. HTTPS on 18187 goes to the single instance. Existing applications use different ports. Stop the foreground launcher with Ctrl+C. Restart it after a host reboot. Never expose these lab identities or the lab database ports to another network.

For the preconfigured Windows lab, use the local launcher described in the private runbook. The launcher pins the temporary certificate key inside a new Edge process. It signs in as viewer by default. The local CA is not added to the host trust store. Browser credentials are restricted to the lab. The ordinary URL alone does not authenticate a user.

## Verification

```bash
export EVIDENCE="$(mktemp -d)" LAB_TAG=release-check
python3 tests/profiles.py
python3 tests/browser.py
python3 tests/cluster.py auth
```

Use Python with Playwright and Chromium for browser tests. Wait a full minute before repeating login throttling checks. The interruption tests below replace only selected **SchemaAtlas lab pods**, temporarily revoke one synthetic database reader, take a short exclusive lock on the sample orders table and create isolated restore targets. Run only in a dedicated environment under your control.

```bash
python3 tests/cluster.py portal mongo
python3 tests/faults.py
python3 tests/recovery.py pg mongo cache maria outage
```

A temporary test release uses deliberately inaccessible targets. Its database health errors are expected. Remove that release only after checking the exact namespace, retained claim and local data policy. Never use these procedures for an existing customer environment.

## Optional native driver checks

On isolated lab nodes, preload the official mysql:8.4 and valkey/valkey:8-alpine images. These checks use a third single-instance test release. No additional database is added to the two main portals.

```bash
python3 lab/extra.py
helm3 upgrade --install adapter-check charts/schema-atlas --kube-context "$LAB_CONTEXT" -n "$LAB_NAMESPACE" \
  -f profiles/extra-demo.yaml --set image.repository=local/schema-atlas,image.tag=release-check,image.pullPolicy=Never --wait
python3 tests/engines.py
```

The optional MySQL and Valkey services use separate credentials and volumes. Scale the optional StatefulSets back to one before repeating on a paused lab. Use the explicit context and namespace throughout. Only the release named adapter-check should target these database fixtures.

## Edge-case test sequence for 0.1.3

Use an isolated namespace starting with `schema-atlas-edge` and point all variables at disposable fixtures only. Set LAB_TAG to 0.1.3, LAB_IMAGE_TAG to the exact local tag, LAB_IMAGE_ID to the image ID reported by containerd, EVIDENCE to a new private directory and LAB_HA_PORT and LAB_SINGLE_PORT to the lab relay ports. Verify the image ID independently on both workers before testing. Use the same image for adapter-check. Install Helm executables named helm3 and helm4 and point helm to Helm 4. Use Python with PyYAML, bcrypt, cryptography and Playwright Chromium.

Run tests/lifecycle.py, tests/historical.py, tests/minimal.py, tests/adapter_edges.py and tests/promotion.py separately. The historical test also pulls the earlier public charts. The promotion drill creates its own replication pair. Run tests/edge_browser.py, tests/states.py and tests/engines.py against the seeded lab. Run tests/pressure.py with load, pressure and persistence in that order, then tests/eviction.py. These cases lock the synthetic orders table, replace the metadata pod or evict one lab replica. Keep credential revocation and database interruption tests separate from every positive connection test. Preserve redacted evidence, check retained claims and review test resources before cleanup.

## Continuous Service checks

Run `python3 tests/rolling.py` in the disposable edge lab after loading the release candidate on both workers. The harness requires Go, Docker and the two-worker Kind fixture. It creates separate metadata, starts two portal pods, builds a non-root synthetic client and mounts only the disposable viewer credential and public CA. The client sends fresh HTTPS reads to the Service IP for 82 seconds, validates the same session after rollback and never logs data or credentials. The interface uses a certificate valid for localhost in this test environment.

To check a published package, point LAB_CHART at its verified archive, LAB_PUBLIC_DIGEST at its signed image manifest digest and LAB_IMAGE_ID at the image identifier the runtime reports for the pinned image. Confirm there are requests in both transition windows and no failures. Results apply to the measured cluster and versions. They do not guarantee unbroken connections for earlier binaries or arbitrary infrastructure.
