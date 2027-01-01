"""Fresh non-demo TLS install with administrator-managed MFA and account recovery."""
from lifecycle import *
import base64,bcrypt
from cryptography.hazmat.primitives.twofactor.totp import TOTP
from cryptography.hazmat.primitives.hashes import SHA1
from databases import pw
def run():
 name="edge-minimal-"+secrets.token_hex(3)
 password=pw()
 def credentials(passphrase,seed):
  user={"Role":"operator","Hash":bcrypt.hashpw(passphrase.encode(),bcrypt.gensalt(10)).decode()}
  if seed:user["TOTP"]=base64.b32encode(seed).decode()
  return {"users.json":json.dumps({"tester":user})}
 def login(c,passphrase,seed):
  if time.time()%30>27:time.sleep(3)
  otp=TOTP(seed,6,SHA1(),30).generate(int(time.time())).decode() if seed else ""
  c.call("login",User="tester",Password=passphrase,OTP=otp)
  result=c.call("session")
  assert result["Role"]=="operator" and not result["Targets"] and not result["Demo"]
  return otp
 seed=secrets.token_bytes(20)
 secret(name,**credentials(password,seed))
 opts=["-f",root/"profiles/minimal.yaml","--set","image.repository=local/schema-atlas,image.tag="+os.environ["LAB_IMAGE_TAG"]+",image.pullPolicy=Never,serviceAccount.create=true,auth.existingSecret="+name]
 helm("helm3","install",name,chart,*opts,"--set","auth.requireTOTP=true")
 with proxy(check(name,1,"minimal-enrolled"),19436):
  c=Client(19436)
  c.call("login",401,User="tester",Password=password)
  token=login(c,password,seed)
  c.call("login",401,User="tester",Password=password,OTP=token)
  c.call("theme",Value="dark")
  old=c
 def rotate(new,seed,required):
  kube("patch","secret",name,"--type=merge","--patch-file=/dev/stdin",data=json.dumps(dict(stringData=credentials(new,seed))))
  helm("helm3","upgrade",name,chart,*opts,"--set","auth.requireTOTP="+str(required).lower()+",limits.slowMs="+str(secrets.randbelow(1000)+501))
 new=pw()
 recovery=secrets.token_bytes(20)
 rotate(new,recovery,True)
 with proxy(check(name,1,"admin-reset"),19436):
  old.call("session",401)
  c=Client(19436)
  c.call("login",401,User="tester",Password=password,OTP=token)
  time.sleep(31)
  login(c,new,recovery)
  assert c.call("state")["Preferences"]["Theme"]=="dark"
 rotate(new,None,False)
 with proxy(check(name,1,"admin-unenroll"),19436):
  c.call("session",401)
  fresh=Client(19436);login(fresh,new,None);fresh.call("logout")
 helm("helm3","uninstall",name)
 print("Non-demo TLS, required TOTP, replay denial, credential reset, previous session revocation, optional factor removal and retained preferences passed")
if __name__=="__main__":run()
