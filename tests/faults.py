"""Test an isolated portal with deliberately bad endpoints. Does not change the shared demo releases."""
from pathlib import Path
import sys,os,subprocess as sp,json,copy,time
root=Path(__file__).resolve().parents[1]
sys.path.insert(0,str(root/'lab'))
from client import Client
from cluster import proxy
from databases import secret,kube,ns,context,pw
import yaml
def check():
 assert ns.startswith("schema-atlas-")and context.startswith("kind-")
 values=yaml.safe_load((root/'profiles/demo.yaml').read_text())
 targets=values["connections"]
 for t in targets:
  t["availableToAdd"]=True
  t["timeoutMs"]=2000
 values["auth"]={"sessionSeconds":15}
 values['image']={'repository':'local/schema-atlas','tag':os.environ.get('LAB_IMAGE_TAG',os.environ['LAB_TAG']),'pullPolicy':'Never'}
 values["security"]={"uid":1000123456,"gid":0,"fsGroup":1000123456}
 targets.append(dict(targets[1],id="wrong-tls",tls=True))
 targets.append(dict(targets[1],id="bad-auth",secret="atlas-fault"))
 targets.append(dict(targets[1],id="unavailable",host="atlas-isolated"))
 if not kube("get","secret","atlas-fault","-o","name",optional=True):secret("atlas-fault",username="atlas_reader",password=pw())
 if not kube("get","svc","atlas-isolated","-o","name",optional=True):
  kube("create","service","clusterip","atlas-isolated","--tcp=5432:5432")
 def upgrade(settings):
  proc=sp.run(['helm3','--kube-context',context,'-n',ns,'upgrade','--install','portal-check',str(root/'charts/schema-atlas'),'-f','-','--wait','--timeout','100s'],input=json.dumps(settings),capture_output=True,text=True,timeout=120)
  assert proc.returncode==0
  kube("rollout","status","deployment/portal-check","--timeout=90s")
  pods=json.loads(kube("get","pods","-l","app.kubernetes.io/instance=portal-check","-o","json"))["items"]
  if os.getenv("LAB_IMAGE_ID"):
   assert all(p["status"]["containerStatuses"][0]["imageID"]==os.environ["LAB_IMAGE_ID"] for p in pods if not p["metadata"].get("deletionTimestamp"))
  return next(p["metadata"]["name"]for p in pods if p['status']['containerStatuses'][0]['ready'] and 'deletionTimestamp' not in p['metadata'])
 with proxy(upgrade(values),19242):
  c=Client(19242)
  s=c.login("admin")
  for t in s["Targets"]:
   if t['Catalog']:c.call("add",Target=t['ID'])
  c.call("test",Target="orders")
  for t,expected in [("wrong-tls","TLS"),("bad-auth","Authentication"),("unavailable","TCP")]:
   error=c.call("test",502,Target=t)["error"]
   assert expected in error or (t=="unavailable" and "timed out" in error),t
  print("Approved target activation, TLS mismatch, wrong credentials and unavailable service checks passed",flush=True)
  c.call("theme",Value="dark")
  time.sleep(16)
  c.call('session',401)
  print("Server enforced session expiry",flush=True)
  c.login("admin")
  assert c.call("state")["Preferences"]["Theme"]=="dark"
  c.call('logout')
 opts=copy.deepcopy(values);opts["limits"]["slowMs"]=101
 with proxy(upgrade(opts),19242):
  c=Client(19242)
  assert c.login("admin")["Preferences"]["Theme"]=="dark";c.call("logout")
 sp.run(['helm3','--kube-context',context,'-n',ns,'rollback','portal-check','0','--wait','--timeout','90s'],check=True,capture_output=True,timeout=110)
 kube("rollout","status","deployment/portal-check","--timeout=90s")
 name=kube("get","pods","-l","app.kubernetes.io/instance=portal-check","-o","jsonpath={.items[0].metadata.name}")
 with proxy(name,19242):
  c=Client(19242);s=c.login("admin")
  assert s['Slow']==5 and s["Preferences"]["Theme"]=="dark"
  c.call("logout")
 print("Single-instance PVC settings survived Helm upgrade and rollback",flush=True)
if __name__=="__main__":check()
