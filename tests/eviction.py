"""Exercise the Eviction API only on the dedicated edge test release."""
from lifecycle import check, ns, kube, proxy, Client, json, os, time, Path
assert ns.startswith("schema-atlas-edge") and os.environ["LAB_IMAGE_ID"]
name = "atlas-ha"
pod = check(name, 2, "before-eviction")
items = json.loads(kube("get", "pods", "-l", "app.kubernetes.io/instance="+name, "-o", "json"))["items"]
survivor, = [p["metadata"]["name"] for p in items if p["metadata"]["name"]!=pod]
assert int(kube("get","pdb",name,"-o","jsonpath={.status.disruptionsAllowed}"))==1
with proxy(pod,19457), proxy(survivor,19458):
 c=Client(19457)
 assert c.login("viewer")["Shared"]
 c.port=19458
 evict=dict(apiVersion="policy/v1",kind="Eviction",metadata=dict(namespace=ns,name=pod))
 start=time.monotonic()
 kube("create","--raw",f"/api/v1/namespaces/{ns}/pods/{pod}/eviction","-f","-",data=json.dumps(evict))
 count=0
 while time.monotonic()-start<45:
  assert len(c.call("read",Target="orders",Read=dict(Object="orders",Limit=3,Timeout=3500))["Rows"])==3
  count+=1
  time.sleep(.25)
 check(name,2,"after-eviction")
 assert c.call("session")["Role"]=="viewer"
 c.call("logout")
 assert not kube("get","pod",pod,"-o","name","--ignore-not-found")
 print("PDB eviction and 45s survivor session soak passed",count,"reads")
 (Path(os.environ["EVIDENCE"])/"eviction.json").write_text(json.dumps(dict(reads=count,seconds=45,evicted=pod,remaining=survivor)))
