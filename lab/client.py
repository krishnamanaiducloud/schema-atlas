"""Kind-only HTTPS client. Trust just the lab certificate, never print requests or cookies."""
from databases import *
import ssl,urllib.request,urllib.error,http.cookiejar
class Client:
 def __init__(self,port):
  self.port=port;self.token=""
  self.jar=http.cookiejar.CookieJar()
  ctx=ssl.create_default_context(cadata=get("atlas-tls","tls.crt"))
  self.send=urllib.request.build_opener(urllib.request.ProxyHandler({}),urllib.request.HTTPSHandler(context=ctx),urllib.request.HTTPCookieProcessor(self.jar))
 def call(self,action,expected=200,**payload):
  hdr={"X-SchemaAtlas":"1","Content-Type":"application/json","X-CSRF":self.token}
  req=urllib.request.Request(f"https://localhost:{self.port}/api",data=json.dumps(dict(Action=action,**payload)).encode(),headers=hdr)
  try:r=self.send.open(req,timeout=18)
  except urllib.error.HTTPError as e:r=e
  with r:
   data=json.load(r)
   assert r.status==expected,(action,r.status,expected)
  if action=="session" and r.status==200:self.token=data["CSRF"]
  return data
 def login(self,name):
  self.call("login",User=name,Password=get("lab-browser",name))
  return self.call("session")
