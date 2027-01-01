"""Supplemental browser checks. Requires a dedicated seeded lab and test identities."""
from pathlib import Path
import os
haPort=int(os.environ.get("LAB_HA_PORT","18186"))
singlePort=int(os.environ.get("LAB_SINGLE_PORT","18187"))
import sys,os,json,hashlib,base64,subprocess as sp
sys.path.insert(0,str(Path(__file__).resolve().parents[1]/"lab"))
from databases import get,ns,context
from playwright.sync_api import sync_playwright,expect
out=Path(os.environ["EVIDENCE"])/"states"
out.mkdir(exist_ok=True)
def capture(p,name):p.screenshot(path=out/(name+".png"),full_page=True)
def start(browser,role):
 p=browser.new_page(viewport={"width":1380,"height":920})
 p.set_default_timeout(10000)
 if role=="admin":p.clock.install()
 p.on("pageerror",lambda e:errors.append(e.name))
 p.on("response",lambda r:responses.append(r.status) if r.status>=400 else None)
 p.goto(f"https://localhost:{haPort}/")
 p.locator("[name=user]").fill(role)
 p.locator("[name=password]").fill(get("lab-browser",role))
 p.locator("#login button").click()
 p.locator(".grid .card").first.wait_for()
 return p
def go(p,name):
 b=p.locator("nav [data-view="+name+"]")
 b.focus();p.keyboard.press("Enter")
 expect(b).to_have_attribute("aria-current","page")
def act(p,action):p.locator('[data-act="'+action+'"]').first.click()
def confirm(p,reason):
 p.locator('dialog input').fill(reason)
 p.locator('dialog .primary').click()
 expect(p.locator('#notice')).to_have_text("Saved.")
def edge(p):
 for key in ("connections","schemas","tables","query","advisor","slow","indexes","replication","security","favorites","audit","settings","overview"):
  go(p,key)
  assert p.locator('h1:visible').count()==1
  urls=p.locator('#page a').evaluate_all('(els)=>els.map(a=>a.getAttribute("href"))')
  assert all(u.startswith("#") and u[1:].split("/")[0] in allowed for u in urls)
 return True
allowed="overview connections schemas tables query advisor slow indexes replication security favorites audit settings".split()
errors=[];responses=[]
with sync_playwright()as pw:
 pem=sp.run(["openssl","x509","-pubkey","-noout"],input=get("atlas-tls","tls.crt").encode(),capture_output=True,check=True).stdout
 der=sp.run(["openssl","pkey","-pubin","-outform","DER"],input=pem,capture_output=True,check=True).stdout
 pin=base64.b64encode(hashlib.sha256(der).digest()).decode()
 b=pw.chromium.launch(args=["--no-sandbox","--ignore-certificate-errors-spki-list="+pin])
 p=start(b,"viewer")
 edge(p);go(p,"tables")
 p.locator("#output tbody").wait_for()
 assert not p.locator('[data-act=export]').count()
 expect(p.locator("#page")).to_contain_text("Export requires operator")
 capture(p,"viewer")
 p.locator("#search").fill("missing-unique-sample")
 act(p,"run");expect(p.locator("#output")).to_contain_text("No matching rows")
 capture(p,"empty")
 go(p,"query")
 p.locator("#sql").fill('[{"$out":"blocked"}]');act(p,"run")
 expect(p.locator("#notice")).to_contain_text("Unsupported read")
 capture(p,"blocked")
 go(p,"security");act(p,"logout");p.locator("#signin").wait_for();p.close()
 p=start(b,"operator");go(p,"query")
 p.locator("#object").select_option("documents/events")
 expect(p.locator("#object")).to_have_value("documents/events")
 p.locator("#sql").fill('[{"$match":{"region":"West"}}]');act(p,"explain")
 expect(p.locator("#output")).to_contain_text("COLLSCAN")
 act(p,"refresh");expect(p.locator("#notice")).to_have_text("")
 go(p,"advisor");expect(p.locator("#page")).to_contain_text("Review an unindexed filter")
 capture(p,"evidence")
 act(p,"snooze");confirm(p,"Temporary lab review")
 act(p,"reopen");confirm(p,"End lab review")
 go(p,"connections")
 assert not p.locator('[data-act=label]').count()
 act(p,"logout");p.locator("#signin").wait_for();p.close()
 p=start(b,"admin");go(p,"connections")
 act(p,"label");p.locator("dialog input").fill("Synthetic")
 with p.expect_response(lambda r:r.url.endswith("/api") and r.request.post_data_json["Action"]=="discover"):
  p.locator("dialog .primary").click()
 expect(p.locator("#notice")).to_have_text("")
 go(p,"overview")
 p.wait_for_function("()=>!document.querySelector('[data-act=label]:disabled')")
 p.clock.fast_forward(62000)
 expect(p.locator("#fresh")).to_contain_text("over one minute")
 capture(p,"stale")
 act(p,"refresh")
 expect(p.locator("#fresh")).to_contain_text("Inventory as of")
 act(p,"logout");p.locator("#signin").wait_for()
 b.close()
 assert responses==[400] and not errors,(responses,errors)
 print("Keyboard navigation, internal destinations, role visibility, empty state, blocked read (expected 400), observed scan finding, snooze/reopen, edit and stale refresh passed")
