"""Native MySQL and Valkey UI conformance on the separate adapter-check lab release."""
from cluster import proxy,kube,Client,out
from databases import get
from playwright.sync_api import sync_playwright,expect
import subprocess as sp,base64,hashlib,json
name=kube("get","pods","-l","app.kubernetes.io/instance=adapter-check","-o","jsonpath={.items[0].metadata.name}")
dest=out/"extra";dest.mkdir(exist_ok=True)
with proxy(name,19252),sync_playwright()as pw:
 pem=sp.run(["openssl","x509","-pubkey","-noout"],input=get("atlas-tls","tls.crt").encode(),capture_output=True,check=True).stdout
 der=sp.run(["openssl","pkey","-pubin","-outform","DER"],input=pem,capture_output=True,check=True).stdout
 pin=base64.b64encode(hashlib.sha256(der).digest()).decode()
 b=pw.chromium.launch(args=["--no-sandbox","--ignore-certificate-errors-spki-list="+pin])
 p=b.new_page(viewport={"width":1400,"height":920})
 p.set_default_timeout(7500)
 errors=[]
 p.on("pageerror",lambda e:errors.append(e.name))
 p.on("console",lambda e:errors.append(e.type)if e.type=="error"else None)
 p.on("response",lambda r:errors.append(r.status) if r.status>=400 else None)
 p.goto("https://localhost:19252/")
 p.locator("[name=user]").fill("operator")
 p.locator("[name=password]").fill(get("lab-browser","operator"))
 p.locator("#login button").click()
 expect(p.locator('.card strong').first).to_have_text("2 / 2")
 def act(a):p.locator('[data-act="'+a+'"]').first.click()
 for key in ["stock","stockcache"]:
  p.locator("nav [data-view=connections]").click()
  p.locator('[data-act=test][data-key="'+key+'"]').click()
  expect(p.locator('#notice')).to_contain_text("verified · "+key)
  p.locator('nav [data-view=schemas]').click()
  expect(p.locator("nav [data-view=schemas]")).to_have_attribute("aria-current","page")
  p.locator('#target').select_option(key)
  expect(p.locator('#page tbody tr')).to_have_count(1)
  p.locator('#page a[href^="#tables/'+key+'/"]').first.click()
  expect(p.locator("#output tbody tr")).to_have_count(10)
  act("next");expect(p.locator("#output p")).to_contain_text("offset 10")
  p.get_by_role("link",name="Open console").click()
  act("run");expect(p.locator("#output tbody tr")).to_have_count(10)
  with p.expect_download() as download:act("export")
  rows=json.loads(download.value.path().read_bytes())
  assert len(rows)==24 and "example.invalid" not in json.dumps(rows) and all("••••" in r.values() for r in rows)
  p.screenshot(path=dest/(key+".png"),full_page=True)
  if key=="stock":
   act("explain");expect(p.locator("#output")).to_contain_text("Access")
  else:expect(p.locator("#page")).to_contain_text("no query planner")
  act("refresh");expect(p.locator("#notice")).to_have_text("")
  p.locator("nav [data-view=advisor]").click()
  expect(p.locator("#page")).to_contain_text("Transport encryption off")
  p.locator("nav [data-view=audit]").click()
  expect(p.locator("#page tbody")).to_contain_text("export")
  print(key,"live connection, schema, page, read, capability, export, advisor, audit passed",len(rows),flush=True)
 act("logout");p.locator("#signin").wait_for();b.close()
 assert not errors,errors
