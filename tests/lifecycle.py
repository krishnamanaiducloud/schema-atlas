"""Disposable Kind installations only. Supply an unused prefix and a seeded edge namespace."""
import os,sys,subprocess as sp,time,json,secrets
from pathlib import Path
from cluster import proxy,Client
from databases import kube,ns,context,secret,get,psql
root=Path(__file__).resolve().parents[1]
chart=root/"charts/schema-atlas"
out=Path(os.environ["EVIDENCE"])/"lifecycle.jsonl"
assert ns.startswith("schema-atlas-edge") and context.startswith("kind-")
def record(**data):
 with out.open("a") as f:f.write(json.dumps(data)+"\n")
 print(data,flush=True)
def helm(tool,*args):
 r=sp.run([tool,"--kube-context",context,"-n",ns,*map(str,args),"--wait","--timeout","150s"],capture_output=True,text=True,timeout=170)
 if r.returncode:
  print("Helm failure",args[:2],r.stderr[-600:],flush=True)
  raise RuntimeError("Lifecycle failed")
def check(name,n,phase):
 kube("rollout","status","deployment/"+name,"--timeout=130s")
 ps=json.loads(kube("get","pods","-l","app.kubernetes.io/instance="+name,"-o","json"))["items"]
 ps=[p for p in ps if not p["metadata"].get("deletionTimestamp")]
 assert len(ps)==n
 for p in ps:
  status=p["status"]["containerStatuses"][0]
  assert status["ready"] and not status["restartCount"]
  if os.getenv("LAB_IMAGE_ID") and phase not in ("0.1.0","to-0.1.1","to-0.1.2","rollback-to-0.1.0"):
   assert status["imageID"]==os.environ["LAB_IMAGE_ID"],"unexpected image"
  spec=p["spec"]
  assert spec["automountServiceAccountToken"] is False and spec["securityContext"]["runAsNonRoot"]
  assert spec["containers"][0]["securityContext"]["readOnlyRootFilesystem"]
 if n>1: assert kube("get","pdb",name,"-o","name")
 record(release=name,phase=phase,imageID=status["imageID"],ready=n,restarts=0,nodes=len({p["spec"]["nodeName"] for p in ps}))
 return ps[0]["metadata"]["name"]
def cycle(tool,n,full):
 name="edge-"+tool+"-"+str(n)+"-"+secrets.token_hex(3)
 opts=["-f",root/"profiles/demo.yaml","-f",root/"profiles/constrained.yaml","--set","image.repository=local/schema-atlas,image.tag="+os.environ.get("LAB_IMAGE_TAG",os.environ["LAB_TAG"])+",image.pullPolicy=Never,serviceAccount.create=true,security.uid=1000123456,security.gid=0,security.fsGroup=1000123456"]
 if n>1:
  db="test_"+secrets.token_hex(6)
  psql("create database "+db+" owner atlas_meta")
  secret(name,url=get("atlas-metadata","url").replace("/atlas_meta?","/"+db+"?"))
  opts+=["--set",f"metadataSecret={name},replicas={n},separateWorkers="+("true" if n==2 else "false")]
 helm(tool,"install",name,chart,*opts)
 pod=check(name,n,"fresh")
 with proxy(pod,19431):
  c=Client(19431); state=c.login("operator")
  assert state["Version"]==os.environ["LAB_TAG"] and state["Shared"]==(n>1)
  c.call("theme",Value="dark")
  c.call("favorite",Key="orders/orders",Value="add")
  assert c.call("read",Target="orders",Read=dict(Object="orders",Limit=1,Timeout=2500))["Rows"]
 def resume(phase):
  with proxy(check(name,n,phase),19431):
   state=c.call("state")
   assert state["Preferences"]["Theme"]=="dark" and state["Preferences"]["Favorites"]["orders/orders"]
   assert c.call("read",Target="orders",Read=dict(Object="orders",Limit=1,Timeout=2500))["Rows"]
 if full:
  helm(tool,"upgrade",name,chart,*opts,"--set","limits.slowMs=101")
  resume("upgrade-session")
  helm(tool,"rollback",name,"1")
  resume("rollback-session")
 helm(tool,"uninstall",name)
 if n==1:
  assert kube("get","pvc",name,"-o","jsonpath={.status.phase}")=="Bound"
  opts+=["--set","persistence.existingClaim="+name]
 if full:
  helm(tool,"install",name,chart,*opts)
  resume("reinstall")
  helm(tool,"uninstall",name)
 record(release=name,phase="uninstalled",retainedPVC=n==1)
if __name__=="__main__":
 for t in ["helm3","helm4"]:
  for count in (1,2,3):
   cycle(t,count,True)
   if count<3:cycle(t,count,False)
