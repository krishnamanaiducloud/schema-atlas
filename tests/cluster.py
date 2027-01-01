"""Lab-only checks. Refuse to interrupt workloads outside this project's fresh namespace."""
from pathlib import Path
import os
haPort=int(os.environ.get("LAB_HA_PORT","18186"))
singlePort=int(os.environ.get("LAB_SINGLE_PORT","18187"))
import sys,os,time,json,subprocess as sp,contextlib
sys.path.insert(0,str(Path(__file__).resolve().parents[1]/'lab'))
from client import Client
from databases import kube,ns,context,get,psql,js
assert ns.startswith("schema-atlas-") and context.startswith("kind-")
out=Path(os.environ['EVIDENCE'])
@contextlib.contextmanager
def proxy(name,port):
 p=sp.Popen(['kubectl','--context',context,'-n',ns,'port-forward','pod/'+name,str(port)+':8080'],stdout=sp.DEVNULL,stderr=sp.DEVNULL)
 try:
  for i in range(30):
   time.sleep(.15)
   try:Client(port).call("bootstrap");break
   except OSError:pass
  else:raise RuntimeError('Port unavailable')
  yield
 finally:p.terminate();p.wait()
def auth(port):
 c=Client(port);s=c.login("viewer")
 assert s["Role"]=="viewer" and all("Ref" not in t and "Host" not in t for t in s["Targets"])
 assert all(k.secure and k.has_nonstandard_attr("HttpOnly") and k.get_nonstandard_attr('SameSite')=='Strict' for k in c.jar)
 token=c.token;c.token="invalid";c.call("state",403);c.token=token
 for action in ["disable","export","exportaudit","label","write","dismiss","delete"]:c.call(action,403,Target="orders")
 for target,obj,query in [("orders","orders","DELETE FROM orders"),("orders","orders","BEGIN"),("orders","orders","SELECT * FROM orders; COMMIT"),("cache","demo","FLUSHALL"),("documents","customers",'[{"$out":"x"}]')]:
  c.call("read",400,Target=target,Read=dict(Object=obj,Query=query,Limit=1,Timeout=3000))
 for lim,ms in [(0,2000),(501,2000),(10,6000)]:
  c.call("read",400,Target="orders",Read=dict(Object="orders",Limit=lim,Timeout=ms))
 c.call("logout");c.call('session',401)
 operator=Client(port);operator.login('operator')
 operator.call('disable',403,Target='orders')
 res=operator.call('export',Target='orders',Read=dict(Object='orders',Timeout=5000))
 assert len(res['Rows'])==48 and all(r['email']=='••••' for r in res['Rows'])
 operator.call('logout')
 c=Client(port);s=c.login('admin')
 assert 'example.invalid' not in json.dumps(s['Audit']) and not any('Query' in v or 'Password'in v for v in s['Audit'])
 c.call('write',403,Target='orders')
 c.call('disable',Target='cache')
 try:c.call('test',409,Target='cache')
 finally:c.call('enable',Target='cache')
 c.call('label',Target='cache',Value='Synthetic')
 c.call('test',Target='cache')
 c.call('logout')
 denied=Client(port)
 for i in range(5):denied.call('login',401,User='limited',Password=os.urandom(10).hex())
 denied.call('login',429,User='limited',Password=os.urandom(10).hex())
 print(port,'TLS, secure cookie, CSRF, role matrix, denied mutations, redaction, query limits, logout, login throttling passed',flush=True)
def failover():
 kube("rollout","status","deployment/atlas-ha","--timeout=120s")
 pods=json.loads(kube('get','pods','-l','app.kubernetes.io/instance=atlas-ha','-o','json'))['items']
 pods=[p for p in pods if p['status']['containerStatuses'][0]['ready'] and 'deletionTimestamp' not in p['metadata']]
 assert len(pods)==2 and len({p['spec']['nodeName'] for p in pods})==2
 a,b=[p['metadata']['name']for p in pods]
 assert a.startswith('atlas-ha-') and b.startswith('atlas-ha-')
 with proxy(a,19231),proxy(b,19232):
  c=Client(19231);s=c.login('operator');assert s['Shared']
  c.port=19232
  assert c.call('state')['Role']=='operator'
  kube('delete','pod',a,'--wait=false')
  kube('wait','--for=delete','pod/'+a,'--timeout=60s')
  assert c.call('state')['Role']=='operator'
  assert len(c.call('read',Target='orders',Read=dict(Object='orders',Limit=5,Timeout=4000))['Rows'])==5
  c.call('logout')
 kube('rollout','status','deployment/atlas-ha','--timeout=100s')
 print('Portal pod replaced. Same session and query passed on second worker.',flush=True)
def primary():
 for i in range(3):
  if js(i,'print(db.hello().isWritablePrimary)',True)=='true':return i
def mongo():
 old=primary();assert old!=None
 assert all(js(i,'print(db.hello().hosts.length)',True)=='3' for i in range(3))
 kube("delete","pod","docs-"+str(old),"--wait=false")
 start=time.monotonic()
 for i in range(40):
  elected=primary()
  if elected!=None and elected!=old:break
  time.sleep(.6)
 else:raise RuntimeError("No new primary")
 elapsed=time.monotonic()-start
 kube('rollout','status','sts/docs','--timeout=120s')
 c=Client(haPort);c.login('admin')
 for i in range(15):
  try:
   data=c.call('read',Target='documents',Read=dict(Object='customers',Limit=100,Timeout=5000))
   assert len(data['Rows'])==36;break
  except AssertionError:time.sleep(1)
 else:raise RuntimeError('post-election read failed')
 c.call('logout')
 print(f'MongoDB elected docs-{elected} after docs-{old} removal. Observed at {elapsed:.2f}s. All 36 customers returned.',flush=True)
if __name__=='__main__':
 for arg in sys.argv[1:]:
  if arg=='auth':
   for port in [haPort,singlePort]:auth(port)
  if arg=='portal':failover()
  if arg=='mongo':mongo()
