"""Local lab only. Fetch the viewer credential in memory and pin the lab TLS key for this Edge process."""
import os,sys,base64,subprocess as sp,hashlib
from playwright.sync_api import sync_playwright
def wsl(*args):
 return sp.check_output(["wsl.exe","-d","Ubuntu","-u","root","--exec",*args],timeout=35,stderr=sp.DEVNULL)
def field(name,key):
 data=wsl("kubectl","--kubeconfig",os.environ["LAB_KUBECONFIG"],"--context",os.environ["LAB_CONTEXT"],"-n",os.environ["LAB_NAMESPACE"],"get","secret",name,"-o","jsonpath={.data."+key+"}")
 return base64.b64decode(data.strip(),validate=True)
def openssl(data,*args):
 return sp.run(["wsl.exe","-d","Ubuntu","-u","root","--exec","openssl",*args],input=data,capture_output=True,timeout=10,check=True).stdout
def launch():
 pem=openssl(field("atlas-tls",r"tls\.crt"),"x509","-noout","-pubkey")
 der=openssl(pem,"pkey","-pubin","-outform","DER")
 pin=base64.b64encode(hashlib.sha256(der).digest()).decode()
 test="--test" in sys.argv
 base="https://localhost:"+("18187" if "--single" in sys.argv else "18186")+"/"
 role="operator" if "--operator" in sys.argv else "viewer"
 with sync_playwright()as pw:
  b=pw.chromium.launch(headless=test,channel="msedge",args=["--disable-sync","--disable-background-networking","--ignore-certificate-errors-spki-list="+pin])
  ctx=b.new_context(viewport={"width":1460,"height":980})
  ctx.route("**/*",lambda r:r.continue_() if r.request.url.startswith(base) else r.abort())
  p=ctx.new_page();p.goto(base);assert p.url==base
  p.locator('[name=user]').fill(role)
  p.locator('[name=password]').fill(field("lab-browser",role).decode())
  p.locator('#login button').click()
  p.locator('#page .card').first.wait_for()
  assert p.locator('.card strong').first.inner_text()=="4 / 4"
  if test:
   print("Local Edge sign-in and inventory passed",role,base)
   p.locator('[data-act=logout]').click()
   p.locator('#signin').wait_for()
  else:
   while not p.is_closed():
    try:p.wait_for_timeout(1000)
    except Exception:break
  b.close()
if __name__=="__main__":
 try:launch()
 except Exception:
  sys.exit("SchemaAtlas lab login failed. Check the namespace, local forwarder, Edge and lab TLS certificate.")
