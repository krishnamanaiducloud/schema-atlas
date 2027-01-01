"""Six-engine, synthetic-only protocol checks against a disposable Kind namespace."""
from pathlib import Path
from cluster import Client,proxy
from databases import get,secret,kube,context,ns,pw
from urllib.parse import quote
import json,os,time,subprocess as sp,yaml,secrets,concurrent.futures as cf
assert context.startswith("kind-") and ns.startswith("schema-atlas-edge")
root=Path(__file__).resolve().parents[1]
targets=sum([yaml.safe_load((root/"profiles"/(f+".yaml")).read_text())["connections"]for f in ("demo","extra-demo")],[])
name="edge-read-"+secrets.token_hex(3)
rows=[];mapping={"orders":("orders",48),"documents":("customers",36),"cache":("demo",32),"inventory":("inventory",30),"stock":("stock",24),"stockcache":("stock",24)}
def endpoint(t,password):
 u=get(t["secret"],"username")
 db="0" if t["type"] in ("redis","valkey") else t["database"]
 return t["type"]+"://"+quote(u,safe="")+":"+quote(password,safe="")+"@"+t["host"]+":"+str(t["port"])+"/"+db
def apply():
 values=dict(demo=True,connections=[],image=dict(repository="local/schema-atlas",tag=os.environ.get("LAB_IMAGE_TAG",os.environ["LAB_TAG"]),pullPolicy="Never"))
 secret(name+"-bad",username="invalid",password=pw())
 for t in targets:
  key=t['id'];ref=name+"-"+key
  secret(ref,uri=endpoint(t,get(t["secret"],"password")))
  values["connections"] += [dict(t,uri=True,secret=ref),dict(t,id=key+"-auth",secret=name+"-bad"),dict(t,id=key+"-dns",host="no-such-service.invalid",timeoutMs=2000),dict(t,id=key+"-tcp",port=1,timeoutMs=1800),dict(t,id=key+"-tls",tls=True,timeoutMs=2000)]
 proc=sp.run(["helm4","--kube-context",context,"-n",ns,"install",name,str(root/"charts/schema-atlas"),"-f","-","--wait","--timeout","120s"],input=json.dumps(values),capture_output=True,text=True,timeout=140)
 if proc.returncode:raise RuntimeError(proc.stderr[-400:])
def test(port):
 c=Client(port);c.login("operator")
 for t in targets:
  key=t["id"];obj,n=mapping[key];q=dict(Object=obj,Limit=7,Timeout=4000)
  assert c.call("test",Target=key,Key="details")["Connected"]
  assert obj in [o["Name"] for o in c.call("discover",Target=key)["Objects"]]
  a=c.call("read",Target=key,Read=q)
  assert len(a["Rows"])==7 and a["More"]
  export=c.call("export",Target=key,Read=q)["Rows"]
  assert len(export)==n and "example.invalid" not in json.dumps(export)
  assert not c.call("read",Target=key,Read=dict(q,Offset=10000))["Rows"]
  for invalid in [dict(q,Limit=501),dict(q,Timeout=5001),dict(q,Offset=-1),dict(q,Query="unsupported syntax")]:
   c.call("read",400,Target=key,Read=invalid)
  for mode in ["auth","dns","tcp","tls"]:
   try:result=c.call("test",502,Target=key+"-"+mode)
   except AssertionError as err:
    if err.args[0][1]!=504:raise
    result={"error":"timeout"}
   assert "://" not in result["error"] and "@" not in result["error"]
  assert c.call("test",Target=key)
  rows.append(dict(engine=t["type"],records=n,negativeCases=8,reconnected=True))
  print(rows[-1],flush=True)
 # Rotate a dedicated Secret only. Observe both boundaries without a pod restart.
 t=next(x for x in targets if x["id"]=="orders")
 for valid in (False,True):
  raw=endpoint(t,get(t["secret"],"password")if valid else pw())
  kube("patch","secret",name+"-orders","--type=merge","--patch-file=/dev/stdin",data=json.dumps(dict(stringData=dict(uri=raw))))
  start=time.monotonic()
  while time.monotonic()-start<155:
   try:c.call("test",200 if valid else 502,Target="orders");break
   except AssertionError:time.sleep(3)
  else:raise RuntimeError("projected secret did not converge")
  print("Projected URI rotation, valid =",valid,round(time.monotonic()-start,2),flush=True)
 c.call("logout")
if __name__=="__main__":
 apply()
 pod=kube("get","pods","-l","app.kubernetes.io/instance="+name,"-o","jsonpath={.items[0].metadata.name}")
 if os.getenv("LAB_IMAGE_ID"): assert kube("get","pod",pod,"-o","jsonpath={.status.containerStatuses[0].imageID}")==os.environ["LAB_IMAGE_ID"]
 with proxy(pod,19442):test(19442)
 (Path(os.environ["EVIDENCE"])/"adapters.json").write_text(json.dumps(rows,indent=2))
 sp.run(["helm4","--kube-context",context,"-n",ns,"uninstall",name,"--wait"],capture_output=True,check=True)
