"""Non-destructive restore drills, synthetic namespace only. Never emit dumps, credentials or raw driver errors."""
from pathlib import Path
import os
haPort=int(os.environ.get("LAB_HA_PORT","18186"))
singlePort=int(os.environ.get("LAB_SINGLE_PORT","18187"))
import sys,os,time,json,subprocess as sp,hashlib,secrets
sys.path.insert(0,str(Path(__file__).resolve().parents[1]/'lab'))
from client import Client
from databases import kube,ns,context,get,psql,js
assert ns.startswith('schema-atlas-') and context.startswith('kind-')
def pg():
 for src in ['synthetic','atlas_meta']:
  target='restore_'+secrets.token_hex(5)
  snapshot=kube('exec','sql-0','--','pg_dump','-h','/tmp','-U','postgres','--no-owner','--no-acl',src)
  assert len(snapshot)>1000
  psql('create database '+target)
  psql(snapshot,target)
  if src=='synthetic':
   check="select md5(string_agg(row_to_json(t)::text,',' order by id)) from orders t;select md5(string_agg(row_to_json(t)::text,',' order by id)) from shipments t;"
   assert psql(check,src)==psql(check,target)
  else:
   assert psql("select count(*) from portal_state where jsonb_array_length(body->'Audit')>0 and body->'Prefs' is not null",target)=='1'
   psql("""update portal_state set body=jsonb_set(body,'{Sessions}','{}');""",target)
   assert psql("select body->'Sessions' from portal_state",target)=='{}'
  print(src,'pg_dump restore verified in',target,'dump SHA256',hashlib.sha256(snapshot.encode()).hexdigest(),flush=True)
def mongo():
 primary=next(i for i in range(3)if js(i,'print(db.hello().isWritablePrimary)',True)=='true')
 target="restore_"+secrets.token_hex(5)
 script="""set -eu
 read -r pw
 echo "password: $pw" | mongodump --config=/dev/stdin --username seed --authenticationDatabase admin --db synthetic --gzip --archive=/tmp/atlas.archive >/dev/null 2>&1
 echo "password: $pw" | mongorestore --config=/dev/stdin --username seed --authenticationDatabase admin --nsFrom='synthetic.*' --nsTo='"""+target+""".*' --gzip --archive=/tmp/atlas.archive >/dev/null 2>&1
 sha256sum /tmp/atlas.archive"""
 root=get("lab-admin","mongo")
 sha=kube("exec","-i",f"docs-{primary}","--","sh","-c",script,data=root+"\n")
 out=js(primary,f"""db.getSiblingDB("admin").auth("seed","{root}");
 for(let n of ["customers","events"]){{let a=db.getSiblingDB("synthetic")[n],b=db.getSiblingDB("{target}")[n];
 if(b.countDocuments()!==36 || JSON.stringify(a.find().sort({{_id:1}}).toArray())!==JSON.stringify(b.find().sort({{_id:1}}).toArray())||a.getIndexes().length!==b.getIndexes().length)quit(2);}}print("verified");""")
 assert out.endswith("verified")
 print("MongoDB archive and restore",target,sha[:64],flush=True)
def cache():
 admin=get('lab-admin','redis')
 script="""set -eu
 read -r REDISCLI_AUTH;export REDISCLI_AUTH
 redis-cli --user seed --rdb /tmp/schema-atlas.rdb >/dev/null 2>&1
 unset REDISCLI_AUTH
 d=$(mktemp -d);cp /tmp/schema-atlas.rdb "$d/dump.rdb"
 redis-server --port 0 --unixsocket "$d/test.sock" --unixsocketperm 700 --dir "$d" --daemonize yes --pidfile "$d/test.pid" --logfile "$d/test.log"
 sleep 1
 redis-cli -s "$d/test.sock" dbsize
 redis-cli -s "$d/test.sock" shutdown nosave
 sha256sum /tmp/schema-atlas.rdb"""
 result=kube('exec','-i','cache-0','--','sh','-c',script,data=admin+'\n')
 assert result.splitlines()[0]=='32'
 print('Redis RDB restored in an isolated Unix socket, 32 keys',result.splitlines()[-1][:64],flush=True)
def outage():
 c=Client(haPort);c.login('admin')
 try:
  psql('alter role atlas_reader nologin')
  c.call("test",502,Target="orders")
  c.call("test",Target="documents")
 finally:psql('alter role atlas_reader login')
 c.call("test",Target="orders")
 print("Credential revocation denied new queries. Other adapter remained healthy. Login restored.",flush=True)
 args=['kubectl','--context',context,'-n',ns,'exec','sql-0','--','psql','-U','postgres','-h','/tmp','-d','synthetic','-c','BEGIN;LOCK TABLE orders IN ACCESS EXCLUSIVE MODE; SELECT pg_sleep(3); ROLLBACK;']
 p=sp.Popen(args,stdout=sp.DEVNULL,stderr=sp.DEVNULL)
 try:
  for _ in range(20):
   if psql("select count(*) from pg_locks where relation='orders'::regclass and mode='AccessExclusiveLock' and granted","synthetic")=='1':break
   time.sleep(.05)
  else:raise RuntimeError("lock not held")
  start=time.monotonic()
  c.call("read",504,Target="orders",Read=dict(Object="orders",Limit=2,Timeout=150))
  assert time.monotonic()-start<2
 finally:p.wait(timeout=10)
 assert len(c.call("read",Target="orders",Read=dict(Object="orders",Limit=2,Timeout=3000))['Rows'])==2
 print("150ms query deadline enforced and query recovered after lock release",flush=True)
 c.call("logout")
def maria():
 target="restore_"+secrets.token_hex(5)
 script='''set -eu
 export MYSQL_PWD="$(cat /run/keys/password)"
 socket=/tmp/mysql.sock
 mariadb --socket=$socket -uroot -e "CREATE DATABASE TARGET"
 mariadb-dump --socket=$socket -uroot --single-transaction synthetic > /tmp/atlas.sql
 mariadb --socket=$socket -uroot TARGET < /tmp/atlas.sql
 mariadb --socket=$socket -uroot --batch --skip-column-names -e 'SELECT COUNT(*) FROM TARGET.inventory;CHECKSUM TABLE synthetic.inventory,TARGET.inventory' '''.replace("TARGET",target)
 rows=kube('exec','maria-0','--','sh','-ec',script).splitlines()
 assert rows[0]=='30' and rows[1].split()[-1]==rows[2].split()[-1] and rows[1].split()[-1]!='NULL'
 print('MariaDB logical restore in',target,'30 rows and matching table checksums')
for arg in sys.argv[1:]:{"maria":maria,"pg":pg,"cache":cache,"mongo":mongo,"outage":outage}[arg]()
