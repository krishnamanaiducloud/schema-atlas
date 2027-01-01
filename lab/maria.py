"""Optional synthetic MariaDB extension for the dedicated lab."""
from databases import *
def provision_maria():
 if not kube("get","secret","maria-init","-o","name",optional=True):
  secret("maria-init",password=pw())
  secret("atlas-maria",username="reader",password=pw())
  db("maria","mariadb:lts",3306,999,1,"export MARIADB_ROOT_PASSWORD_FILE=/run/keys/password MARIADB_ROOT_HOST=localhost; exec docker-entrypoint.sh mariadbd --socket=/tmp/mysql.sock --pid-file=/tmp/mysql.pid --skip-log-bin","/var/lib/mysql","maria-init")
 kube("rollout","status","statefulset/maria","--timeout=120s")
 passwd=get("atlas-maria","password")
 command='export MYSQL_PWD="$(cat /run/keys/password)"; exec mariadb --socket=/tmp/mysql.sock -uroot --batch'
 out=kube("exec","-i","maria-0","--","sh","-c",command,data=f"""
 CREATE DATABASE IF NOT EXISTS synthetic;
 CREATE OR REPLACE TABLE synthetic.inventory(id INT PRIMARY KEY, location VARCHAR(20), units INT, email VARCHAR(90));
 INSERT INTO synthetic.inventory SELECT seq, IF(seq%2=0,'West','East'), seq*5, 'demo@example.invalid' FROM seq_1_to_30;
 CREATE USER IF NOT EXISTS 'reader'@'%' IDENTIFIED BY '{passwd}';
 GRANT SELECT ON synthetic.* TO 'reader'@'%';
 SELECT COUNT(*) FROM synthetic.inventory;
 """.replace("INSERT INTO","USE synthetic; INSERT INTO"))
 assert out.endswith("30")
 print("30 synthetic inventory rows")
if __name__=="__main__":provision_maria()
