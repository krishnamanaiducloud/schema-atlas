"""Render and lint every supported overlay and reject unsafe combinations."""
import json,subprocess as sp,yaml
from pathlib import Path
root=Path(__file__).resolve().parents[1]
chart=root/"charts/schema-atlas"
def helm(tool,action,values,valid=True):
 args=[tool,action]+(["schema-lab"] if action=="template" else [])+[str(chart)]+values
 r=sp.run(args,capture_output=True,text=True,timeout=30)
 if valid!=(r.returncode==0):raise AssertionError([args,r.stderr[:450],r.stdout[:240]])
 if valid and action=="template":
  items=[d for d in yaml.safe_load_all(r.stdout)if d]
  d=next(d for d in items if d["kind"]=="Deployment")
  spec=d["spec"]["template"]["spec"]
  assert spec["terminationGracePeriodSeconds"]>=35
  if "serviceAccount.create=true" not in str(values):assert spec["serviceAccountName"]=="default"
  if d["spec"]["replicas"]>1:assert d["spec"]["minReadySeconds"]>=5
  assert not spec["automountServiceAccountToken"] and spec["securityContext"]["runAsNonRoot"]
  c=spec["containers"][0]["securityContext"]
  assert c["readOnlyRootFilesystem"] and not c["allowPrivilegeEscalation"] and c["capabilities"]["drop"]==["ALL"]
  if d["spec"]["replicas"]>1:
   if any("ha.yaml" in str(x) for x in values):assert "affinity" in spec
   assert any(x["kind"]=="PodDisruptionBudget" for x in items)
  if any("openshift" in str(p)for p in values):assert "runAsUser" not in spec["securityContext"]
count=0
for tool in ["helm3","helm"]:
 for platform in ["kubernetes","kind","k3s","minikube","rancher","openshift","aks","eks","gke"]:
  for size in ["single","ha","ha-three"]:
   for source in ["demo","external","extra-demo"]:
    values=[]
    for x in [platform,size,source]:values+=["-f",str(root/"profiles"/(x+".yaml"))]
    for action in ["template","lint"]:helm(tool,action,values);count+=1
 for bad in ["replicas=2","limits.rows=0","security.uid=0","tls.enabled=false","replicas=0","limits.timeoutMs=60000","ingress.enabled=true"]:
  helm(tool,"template",["--set",bad],False);count+=1
 helm(tool,"template",["--set","ingress.enabled=true,ingress.host=atlas.example.test,networkPolicy.enabled=true"]);count+=1
 for overlay in ("minimal","constrained"):
  for action in ("template","lint"):
   helm(tool,action,["-f",str(root/"profiles"/(overlay+".yaml"))]);count+=1
 for bad in ["auth.existingSecret=","tls.existingSecret=","replicas=33","limits.rows=501","limits.timeoutMs=99","auth.sessionSeconds=86401","auth.identity.disableLocal=true","auth.identity.issuer=http://id.invalid","auth.requireTOTP=invalid","image.digest=bogus","serviceAccount.annotations.key=invalid","replicas=two","limits.rows=null","secretPassword=unsafe"]:
  helm(tool,"template",["--set",bad],False);count+=1
 for good in ["limits.rows=500,limits.timeoutMs=10000","auth.sessionSeconds=10","auth.requireTOTP=true","serviceAccount.create=true,serviceAccount.annotations.example=enabled","ingress.enabled=true,ingress.host=atlas.example.test,ingress.annotations.issuer=lab"]:
  helm(tool,"template",["--set",good]);count+=1
print("Helm checks passed",count)
