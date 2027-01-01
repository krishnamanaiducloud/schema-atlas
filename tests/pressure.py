"""Bounded synthetic load, safe query deadlines, concurrent metadata and recovery."""
from cluster import Client,kube,ns,context,get,psql,proxy
from pathlib import Path
import os,concurrent.futures as cf,statistics,time,subprocess as sp,sys,json,threading
assert ns.startswith("schema-atlas-edge") and context.startswith("kind-")
out=Path(os.environ["EVIDENCE"])
port=int(os.environ["LAB_HA_PORT"])
def exercise():
 start=time.monotonic()
 clients=[Client(port) for _ in range(8)]
 for i,c in enumerate(clients):c.login("admin" if i%2 else "operator")
 def work(i):
  c=clients[i];dur=[]
  for j in range(32):
   then=time.monotonic();kind="export" if j%4==0 else "read"
   data=c.call(kind,Target="orders",Read=dict(Object="orders",Limit=10,Timeout=4000))
   dur.append(round(1000*(time.monotonic()-then),1))
   assert len(data["Rows"])==(48 if kind=="export" else 10)
   if j%8==0:c.call("favorite",Key="orders/orders",Value="add")
  return dur
 with cf.ThreadPoolExecutor(8) as pool:durs=sorted(sum(pool.map(work,range(8)),[]))
 for c in clients:
  assert c.call("state")["Preferences"]["Favorites"]["orders/orders"]
  c.call("logout")
 result=dict(sessions=len(clients),operations=len(durs),exports=64,medianMs=statistics.median(durs),p95Ms=durs[int(.95*len(durs))],maxMs=max(durs),elapsed=round(time.monotonic()-start,2))
 print(result,flush=True)
 (out/"load.json").write_text(json.dumps(result,indent=2))
def persistence():
 c=Client(port);c.login("admin")
 c.call("favorite",Key="orders/orders",Value="add")
 c.call("save",Target="orders",Key="orders/orders",Value="SELECT * FROM orders",Read=dict(Object="orders"))
 before=c.call("state")["Preferences"]
 for k in ("Favorites","Saved"):assert before[k]["orders/orders"]
 start=time.monotonic()
 kube("delete","pod","sql-0","--wait=true","--timeout=90s")
 kube("rollout","status","sts/sql","--timeout=120s")
 for _ in range(50):
  try:
   assert c.call("state")["Preferences"]==before
   assert len(c.call("read",Target="orders",Read=dict(Object="orders",Limit=5,Timeout=4000))["Rows"])==5
   break
  except (OSError,AssertionError):time.sleep(1)
 else:raise RuntimeError("session or preferences did not recover")
 c.call("logout")
 print("Single PostgreSQL writer pod replacement, retained state, query and session recovered after",round(time.monotonic()-start,2),flush=True)
def pressure():
 pod=kube("get","pods","-l","app.kubernetes.io/instance=atlas-ha","-o","jsonpath={.items[0].metadata.name}")
 with proxy(pod,19455):
  c=Client(19455);c.login("operator")
  import copy
  clients=[Client(19455) for i in range(20)]
  for client in clients:
   client.token=c.token
   for cookie in c.jar:client.jar.set_cookie(copy.copy(cookie))
  barrier=threading.Barrier(len(clients))
  def run(client):
   barrier.wait(timeout=8)
   try:client.call("read",504,Target="orders",Read=dict(Object="orders",Limit=4,Timeout=1100));return 504
   except AssertionError as e:
    if e.args[0][1]==429:return 429
    raise
  cmd=["kubectl","--context",context,"-n",ns,"exec","sql-0","--","psql","-U","postgres","-h","/tmp","-d","synthetic","-c","BEGIN;LOCK TABLE orders IN ACCESS EXCLUSIVE MODE;SELECT pg_sleep(5);ROLLBACK;"]
  p=sp.Popen(cmd,stdout=sp.DEVNULL,stderr=sp.DEVNULL)
  try:
   for _ in range(16):
    if psql("select count(*) from pg_locks where relation='orders'::regclass and mode='AccessExclusiveLock' and granted","synthetic")=="1":break
    time.sleep(.08)
   else:raise RuntimeError("fixture not ready")
   with cf.ThreadPoolExecutor(20)as pool:codes=list(pool.map(run,clients))
  finally:p.wait(timeout=18)
  assert 429 in codes and 504 in codes
  assert c.call("read",Target="orders",Read=dict(Object="orders",Limit=4,Timeout=3000))["Rows"]
  c.call("logout")
  print("Busy",codes.count(429),"deadline",codes.count(504),"successful post-pressure read",flush=True)
if __name__=="__main__":
 for arg in sys.argv[1:]:{"load":exercise,"pressure":pressure,"persistence":persistence}[arg]()
