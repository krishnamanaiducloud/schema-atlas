"""Synthetic Kind lab only. Requires an explicitly selected Kind context and a dedicated namespace."""
import subprocess as sp, os, json, base64, secrets, hashlib, time, sys
ns=os.environ["LAB_NAMESPACE"]
context=os.environ["LAB_CONTEXT"]
assert context.startswith("kind-") and ns.startswith("schema-atlas-")
def kube(*args,data=None,optional=False):
 p=sp.run(["kubectl","--context",context,"-n",ns,*args],input=data,text=True,capture_output=True,timeout=150)
 if p.returncode and not optional:raise RuntimeError("kubectl failed: "+args[0]+" "+args[1]+" (sensitive output withheld)")
 return p.stdout.strip()
def create(kind,name,**fields):
 body=dict(apiVersion="apps/v1" if kind=="StatefulSet" else "v1",kind=kind,metadata=dict(name=name,namespace=ns),**fields)
 print(kube("create","-f","-",data=json.dumps(body)),flush=True)
def secret(name,**data):create("Secret",name,stringData=data)
def get(name,key):
 return base64.b64decode(json.loads(kube("get","secret",name,"-o","json"))["data"][key]).decode()
def pw():return secrets.token_hex(28)
def db(name,image,port,uid,count,command,path,secretName):
 labels={"app":name}
 create("Service",name,spec=dict(clusterIP="None",publishNotReadyAddresses=True,selector=labels,ports=[dict(name="db",port=port)]))
 security=dict(runAsNonRoot=True,runAsUser=uid,runAsGroup=uid,fsGroup=uid,seccompProfile=dict(type="RuntimeDefault"))
 c=dict(name=name,image=image,imagePullPolicy="IfNotPresent",securityContext=dict(allowPrivilegeEscalation=False,readOnlyRootFilesystem=True,capabilities=dict(drop=["ALL"])),command=["sh","-ec",command],ports=[dict(containerPort=port)],volumeMounts=[dict(name="store",mountPath=path),dict(name="tmp",mountPath="/tmp"),dict(name="auth",mountPath="/run/keys",readOnly=True)],resources=dict(requests=dict(cpu="30m",memory="64Mi"),limits=dict(cpu="1",memory="768Mi")),readinessProbe=dict(tcpSocket=dict(port=port),periodSeconds=3))
 spec=dict(automountServiceAccountToken=False,securityContext=security,containers=[c],volumes=[dict(name="tmp",emptyDir={}),dict(name="auth",secret=dict(secretName=secretName,defaultMode=288))],topologySpreadConstraints=[dict(maxSkew=1,topologyKey="kubernetes.io/hostname",whenUnsatisfiable="ScheduleAnyway",labelSelector=dict(matchLabels=labels))])
 if port==5432:
  spec["volumes"].append(dict(name="socket",emptyDir={}))
  c["volumeMounts"].append(dict(name="socket",mountPath="/run/postgresql"))
 claim=dict(metadata=dict(name="store"),spec=dict(accessModes=["ReadWriteOnce"],resources=dict(requests=dict(storage="2Gi"))))
 create("StatefulSet",name,spec=dict(serviceName=name,replicas=count,podManagementPolicy="Parallel",selector=dict(matchLabels=labels),template=dict(metadata=dict(labels=labels),spec=spec),volumeClaimTemplates=[claim]))
def provision():
 assert not kube("get","secret","lab-admin","-o","name",optional=True)
 pg=pw();cache=pw();cacheAdmin=pw();meta=pw()
 secret("lab-admin",postgres=pg,mongo=pw(),redis=cacheAdmin)
 secret("pg-admin",postgres=pg)
 secret("atlas-metadata",url=f"postgresql://atlas_meta:{meta}@sql:5432/atlas_meta?sslmode=disable")
 secret("mongo-internal",key=base64.b64encode(secrets.token_bytes(420)).decode())
 secret("redis-acl",acl="user default off\nuser seed on #"+hashlib.sha256(cacheAdmin.encode()).hexdigest()+" ~* +@all\nuser reader on #"+hashlib.sha256(cache.encode()).hexdigest()+" ~demo:* +ping +scan +type +ttl +info +hello\n")
 for a,u,p in [("cache","reader",cache),("documents","reader",pw()),("orders","atlas_reader",pw())]:secret("atlas-"+a,username=u,password=p)
 db("sql","atlas-lab/postgres:r1",5432,70,1,"export PGDATA=/var/lib/postgresql/data/db POSTGRES_PASSWORD_FILE=/run/keys/postgres; exec docker-entrypoint.sh postgres -c unix_socket_directories=/tmp,/run/postgresql -c log_statement=none -c log_min_error_statement=panic","/var/lib/postgresql/data","pg-admin")
 db("cache","atlas-lab/redis:r1",6379,999,1,"exec redis-server --dir /data --aclfile /run/keys/acl --appendonly yes","/data","redis-acl")
 db("docs","mongo:8.0",27017,999,3,"umask 077; cp /run/keys/key /tmp/key; chmod 400 /tmp/key; exec mongod --dbpath /data/db --bind_ip_all --replSet atlas --keyFile /tmp/key --wiredTigerCacheSizeGB 0.25","/data/db","mongo-internal")
def psql(text,db="postgres"):
 return kube("exec","-i","sql-0","--","psql","-h","/tmp","-U","postgres","-d",db,"-Atq","-v","ON_ERROR_STOP=1",data=text)
def js(i,code,optional=False):
 return kube("exec","-i",f"docs-{i}","--","env","HOME=/tmp","MONGOSH_DISABLE_TELEMETRY=1","mongosh","--quiet","--norc","--file","/dev/stdin",data=code,optional=optional)
def seed():
 for db in ["cache","sql","docs"]:kube("rollout","status","statefulset/"+db,"--timeout=120s")
 p=get("atlas-orders","password")
 meta=get("atlas-metadata","url").split("@")[0].split(":")[-1]
 if psql("select count(*) from pg_database where datname='atlas_meta'")=="0":
  psql(f"""create role atlas_meta login password '{meta}';
create database atlas_meta owner atlas_meta;
revoke all on database atlas_meta from public;
create role atlas_reader login password '{p}';
create database synthetic;
revoke all on database synthetic from public;
grant connect on database synthetic to atlas_reader;""")
  psql("""create table orders(id integer primary key, region text, amount int, email text);
insert into orders select i, (array['East','West','North','South'])[i%4+1], 19*i, 'demo'||i||'@example.invalid' from generate_series(1,48)i;
create table shipments as select id,region from orders;
create index shipment_region on shipments(region);
grant select on orders,shipments to atlas_reader;
analyze orders;analyze shipments;""","synthetic")
 r=get("lab-admin","redis")
 kube("exec","-i","cache-0","--","sh","-c",'read -r REDISCLI_AUTH; export REDISCLI_AUTH; exec redis-cli --user seed --pipe',data=r+"\n"+"".join(f"SET demo:item{i:02d} synthetic{i}\r\n" for i in range(32)))
 hosts=[dict(_id=i,host=f"docs-{i}.docs.{ns}.svc.cluster.local:27017")for i in range(3)]
 js(0,'printjson(rs.initiate('+json.dumps(dict(_id="atlas",members=hosts))+'))',True)
 for _ in range(30):
  for i in range(3):
   if js(i,"print(db.hello().isWritablePrimary)",True)=="true":break
  else:time.sleep(1);continue
  break
 else:raise RuntimeError("election timeout")
 root=get("lab-admin","mongo")
 user=get("atlas-documents","password")
 js(i,f"""let a=db.getSiblingDB("admin");
 try{{a.createUser({{user:"seed",pwd:"{root}",roles:["root"]}})}}catch(e){{}}
 if(!a.auth("seed","{root}"))quit(2);
 let d=db.getSiblingDB("synthetic");
 if(!a.getRole("schemaAtlasStatus"))a.createRole({{role:"schemaAtlasStatus",privileges:[{{resource:{{cluster:true}},actions:["replSetGetStatus"]}}],roles:[]}});
 const readRoles=[{{role:"read",db:"synthetic"}},{{role:"schemaAtlasStatus",db:"admin"}}];
 if(!d.getUser("reader"))d.createUser({{user:"reader",pwd:"{user}",roles:readRoles}});
 else d.updateUser("reader",{{roles:readRoles}});
 for(let n=1;n<=36;n++)for(let c of ["customers","events"])d[c].replaceOne({{_id:n}},{{_id:n,region:n%2?"West":"East",name:"Sample "+n,active:n%3===0,email:"demo@example.invalid"}},{{upsert:true}});
 d.customers.createIndex({{region:1}});
 print(d.events.countDocuments());""")
 print("Synthetic database seed completed")
if __name__=="__main__":
 if sys.argv[1]=="create":provision()
 elif sys.argv[1]=="seed":seed()
