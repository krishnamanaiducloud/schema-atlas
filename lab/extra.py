"""Optional isolated MySQL and Valkey conformance fixtures on prepared lab nodes."""
from databases import *
def provision():
 if not kube("get","secret","atlas-mysql","-o","name",optional=True):
  secret("mysql-init",password=pw())
  secret("atlas-mysql",username="reader",password=pw())
  db("mysql-lab","mysql:8.4",3306,999,1,"export MYSQL_ROOT_PASSWORD_FILE=/run/keys/password MYSQL_ROOT_HOST=localhost; exec docker-entrypoint.sh mysqld --socket=/tmp/mysql.sock --pid-file=/tmp/mysql.pid --mysqlx=0 --skip-log-bin --secure-file-priv=NULL","/var/lib/mysql","mysql-init")
 if not kube("get","secret","atlas-valkey","-o","name",optional=True):
  user=pw();seeder=pw()
  secret("atlas-valkey",username="reader",password=user)
  secret("valkey-init",password=seeder)
  secret("valkey-acl",acl="user default off\nuser seed on #"+hashlib.sha256(seeder.encode()).hexdigest()+" ~* +@all\nuser reader on #"+hashlib.sha256(user.encode()).hexdigest()+" ~stock:* +ping +scan +type +ttl +info +hello\n")
  db("valkey-lab","valkey/valkey:8-alpine",6379,999,1,"exec valkey-server --dir /data --aclfile /run/keys/acl --appendonly yes","/data","valkey-acl")
 for target in ["valkey-lab","mysql-lab"]:kube("rollout","status","sts/"+target,"--timeout=110s")
 p=get("atlas-mysql","password")
 q="CREATE DATABASE IF NOT EXISTS synthetic; USE synthetic; CREATE TABLE IF NOT EXISTS stock(id int PRIMARY KEY,region varchar(20),email varchar(50)); CREATE USER IF NOT EXISTS 'reader'@'%' IDENTIFIED BY '"+p+"'; GRANT SELECT ON synthetic.* TO 'reader'@'%';"
 q+="INSERT IGNORE INTO stock VALUES "+",".join("(%d,'%s','sample@example.invalid')"%(i,"West" if i%2 else "East")for i in range(1,25))+"; SELECT COUNT(*) FROM stock;"
 result=kube("exec","-i","mysql-lab-0","--","sh","-c",'export MYSQL_PWD="$(cat /run/keys/password)"; exec mysql --socket=/tmp/mysql.sock -uroot --batch',data=q)
 assert result.endswith("24")
 k=get("valkey-init","password")
 result=kube("exec","-i","valkey-lab-0","--","sh","-c",'read -r REDISCLI_AUTH; export REDISCLI_AUTH; exec valkey-cli --user seed --pipe-timeout 5 --pipe',data=k+"\n"+"".join(f"SET stock:demo{i:02d} synthetic{i}\r\n" for i in range(24)))
 assert "errors: 0" in result
 print("Verified two synthetic seeds")
if __name__=="__main__":provision()
