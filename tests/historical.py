"""Exercise signed historic releases in an isolated Kind namespace only."""
from lifecycle import *
import tempfile
def check_version(name,client,version,step):
 with proxy(check(name,1,step),19437):
  if client is None:
   client=Client(19437);state=client.login("operator")
   client.call("theme",Value="dark")
   client.call("favorite",Key="orders/orders")
  state=client.call("state")
  assert state["Version"]==version and state["Preferences"]["Theme"]=="dark" and state["Preferences"]["Favorites"]["orders/orders"]
  assert len(client.call("read",Target="orders",Read=dict(Object="orders",Limit=4,Timeout=3500))["Rows"])==4
 return client
def upgrade(tool):
 name="edge-history-"+secrets.token_hex(3)
 oci="oci://ghcr.io/krishnamanaiducloud/schema-atlas"
 common=["-f",root/"profiles/demo.yaml"]
 helm(tool,"install",name,oci,"--version","0.1.0",*common)
 client=check_version(name,None,"0.1.0","0.1.0")
 for v in ("0.1.1","0.1.2"):
  opt=[oci,"--version",v] if v=="0.1.1" else [chart,"--set","image.repository=local/schema-atlas,image.tag="+os.environ.get("LAB_IMAGE_TAG",os.environ["LAB_TAG"])+",image.pullPolicy=Never"]
  helm(tool,"upgrade",name,*opt,*common)
  check_version(name,client,v,"to-"+v)
 helm(tool,"rollback",name,"1")
 check_version(name,client,"0.1.0","rollback-to-0.1.0")
 helm(tool,"upgrade",name,chart,"--set","image.repository=local/schema-atlas,image.tag="+os.environ.get("LAB_IMAGE_TAG",os.environ["LAB_TAG"])+",image.pullPolicy=Never",*common)
 check_version(name,client,"0.1.2","direct-0.1.0-to-0.1.2")
 helm(tool,"uninstall",name)
if __name__=="__main__":
 for tool in ("helm3","helm4"):upgrade(tool)
