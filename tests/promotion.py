"""Manual PostgreSQL streaming standby promotion in a dedicated synthetic namespace.
The original writer stays fenced. This does not simulate a managed HA control plane.
"""
from lifecycle import *
from databases import db,pw,create
assert ns.startswith("schema-atlas-edge")
pair="writer-"+secrets.token_hex(3)
a,b=pair+"-a",pair+"-b"
path="/var/lib/postgresql/data"
def sql(host,statement,dbname="postgres"):
 return kube("exec","-i",host+"-0","--","psql","-h","/tmp","-U","postgres","-Atq","-v","ON_ERROR_STOP=1","-d",dbname,data=statement)
def ready(host):
 kube("rollout","status","statefulset/"+host,"--timeout=130s")
def run():
 meta=pw();replica=pw()
 secret(pair,postgres=pw(),replica=replica)
 secret(pair+"-url",url="postgresql://edge_meta:"+meta+"@"+pair+":5432/edge?sslmode=disable")
 create("Service",pair,spec=dict(selector={"app":a},ports=[dict(port=5432)]))
 common="export PGDATA="+path+"/data POSTGRES_PASSWORD_FILE=/run/keys/postgres; "
 server="exec docker-entrypoint.sh postgres -c unix_socket_directories=/tmp,/run/postgresql -c log_statement=none -c log_min_error_statement=panic"
 db(a,"atlas-lab/postgres:r1",5432,70,1,common+server,path,pair)
 ready(a)
 sql(a,"create role edge_repl replication login password '"+replica+"'; create role edge_meta login password '"+meta+"'; create database edge owner edge_meta;")
 kube("exec",a+"-0","--","sh","-ec",'echo "host replication edge_repl all scram-sha-256" >> '+path+'/data/pg_hba.conf')
 assert sql(a,"select pg_reload_conf()")=="t"
 standby=common+'export PGPASSWORD="$(cat /run/keys/replica)"; if ! test -f "$PGDATA/PG_VERSION"; then pg_basebackup --checkpoint=fast -h '+a+' -U edge_repl -D "$PGDATA" -X stream -R; fi; '+server
 db(b,"atlas-lab/postgres:r1",5432,70,1,standby,path,pair)
 ready(b)
 assert sql(b,"select pg_is_in_recovery()")=="t"
 helm("helm4","install",pair+"-portal",chart,"-f",root/"profiles/demo.yaml","-f",root/"profiles/ha.yaml","--set","metadataSecret="+pair+"-url,image.repository=local/schema-atlas,image.tag="+os.environ.get("LAB_IMAGE_TAG",os.environ["LAB_TAG"])+",image.pullPolicy=Never")
 pod=check(pair+"-portal",2,"standby-streaming")
 with proxy(pod,19443):
  c=Client(19443);c.login("admin")
  c.call("theme",Value="dark")
  lsn=sql(a,"select pg_current_wal_flush_lsn()")
  for _ in range(30):
   if sql(b,"select pg_last_wal_replay_lsn()>='"+lsn+"'::pg_lsn")=="t":break
   time.sleep(.5)
  else:raise RuntimeError("standby behind")
  start=time.monotonic()
  kube("scale","sts/"+a,"--replicas=0")
  kube("wait","--for=delete","pod/"+a+"-0","--timeout=90s")
  assert sql(b,"select pg_promote(true,30)")=="t"
  assert sql(b,"select pg_is_in_recovery()")=="f"
  kube("patch","svc",pair,"--type=merge","-p",json.dumps({"spec":{"selector":{"app":b}}}))
  for _ in range(45):
   try:
    assert c.call("state")["Preferences"]["Theme"]=="dark"
    c.call("theme",Value="light")
    assert c.call("state")["Preferences"]["Theme"]=="light"
    assert len(c.call("read",Target="orders",Read=dict(Object="orders",Limit=3,Timeout=3000))["Rows"])==3
    break
   except (OSError,AssertionError):time.sleep(.7)
  else:raise RuntimeError("metadata writer recovery timeout")
  print("Fenced primary, promoted caught-up standby, same session, read and preference update",round(time.monotonic()-start,2),flush=True)
  c.call("logout")
 check(pair+"-portal",2,"promoted")
 helm("helm4","uninstall",pair+"-portal")
 kube("scale","sts/"+b,"--replicas=0")
if __name__=="__main__":run()
