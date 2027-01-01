"""Read-only database checks and portal-only UI mutations on the explicitly selected synthetic lab."""
from pathlib import Path
import os
haPort=int(os.environ.get("LAB_HA_PORT","18186"))
singlePort=int(os.environ.get("LAB_SINGLE_PORT","18187"))
import sys,os,json,time,hashlib,base64,subprocess as sp
sys.path.insert(0,str(Path(__file__).resolve().parents[1]/"lab"))
from databases import get
from playwright.sync_api import sync_playwright,expect
out=Path(os.environ["EVIDENCE"])
views="overview connections schemas tables query advisor slow indexes replication security favorites audit settings".split()
def matrix(browser,port,mobile):
 label=str(port)+("-mobile" if mobile else "-desktop")
 dest=out/label;dest.mkdir(exist_ok=True,parents=True)
 page=browser.new_page(viewport={"width":390 if mobile else 1480,"height":844 if mobile else 990},accept_downloads=True)
 page.set_default_timeout(8500)
 errors=[];net=[]
 page.on("requestfailed",lambda r:net.append(r.failure) if r.url.endswith("/api") else None)
 page.on("pageerror",lambda e:errors.append(e.name))
 page.on("console",lambda e:errors.append(e.type)if e.type=="error"else None)
 page.on("response",lambda r:net.append(r.status) if r.status>=400 else None)
 page.goto(f"https://localhost:{port}/")
 page.locator('[name="user"]').fill("admin")
 page.locator('[name="password"]').fill(get("lab-browser","admin"))
 page.locator("#login button").click()
 page.locator("#page .grid").wait_for()
 def tab(v):
  if mobile:page.locator('#menu').click()
  page.locator('nav [data-view="'+v+'"]').click()
  page.locator('nav [data-view="'+v+'"][aria-current]').wait_for(state="attached")
  if v=="tables":page.locator('#output tbody').wait_for()
 def act(name):
  b=page.locator('[data-act="'+name+'"]').first
  b.click()
 def capture(name):
  assert page.evaluate("document.documentElement.scrollWidth <= innerWidth+1"),(label,name,"overflow")
  # Long mobile audit histories can exceed Chromium's maximum bitmap dimensions.
  width,height=page.evaluate("[document.documentElement.scrollWidth,document.documentElement.scrollHeight]")
  if height<=12000:
   page.screenshot(path=dest/(name+'.png'),full_page=True)
   return
  for part,y in enumerate(range(0,height,7000)):
   suffix=f"-part{part+1:02}" if part else ""
   page.screenshot(path=dest/(name+suffix+'.png'),full_page=True,clip=dict(x=0,y=y,width=width,height=min(7000,height-y)))
 assert page.locator("#page .card strong").first.inner_text()=="4 / 4"
 for v in views:
  tab(v)
  capture(v)
  print(label,v,flush=True)
 tab("overview")
 for i in range(8):
  page.locator(".card").nth(i).click()
  page.wait_for_function("!location.hash.startsWith('#overview')")
  tab("overview")
 tab("connections")
 for name in ["orders","documents","cache","inventory"]:
  page.locator('[data-act=test][data-key="'+name+'"]').click()
  expect(page.locator('#notice')).to_contain_text("verified · "+name)
 tab('schemas')
 page.locator('#target').select_option('orders')
 expect(page.locator('tbody tr')).to_have_count(2)
 page.get_by_role("link",name="orders",exact=True).last.click()
 page.locator('#output tbody').wait_for()
 tab("tables")
 totals={}
 for value,expected in [('documents/customers',36),('documents/events',36),('orders/orders',48),('orders/shipments',48),('cache/demo',32),('inventory/inventory',30)]:
  page.locator('#object').select_option(value)
  page.wait_for_function("v=>location.hash.endsWith(v)",arg=value)
  page.locator('#output tbody tr').first.wait_for()
  act('next');expect(page.locator('#output p')).to_contain_text('offset 10')
  act('prev');expect(page.locator('#output p')).to_contain_text('offset 0')
  act('json');page.locator('#output pre').wait_for();act('grid')
  page.locator('#sort').select_option(index=1)
  expect(page.locator('#notice')).to_have_text('')
  act('direction');expect(page.locator('[data-act=direction]')).to_have_text('Descending')
  with page.expect_download() as dl:act("export")
  rows=json.loads(dl.value.path().read_bytes());totals[value]=len(rows)
  assert len(rows)==expected and "example.invalid" not in json.dumps(rows),(value,len(rows))
  page.locator('#search').fill("West" if value!='cache/demo' else 'demo:item01')
  act("run");expect(page.locator('#output tbody tr').first).to_be_visible()
  with page.expect_download() as dl:act("export")
  subset=json.loads(dl.value.path().read_bytes())
  assert 0<len(subset)<expected and all((r.get("location")=="West" if value=="inventory/inventory" else r.get("key")=="demo:item01" if value=="cache/demo" else r.get("region")=="West") for r in subset)
  page.get_by_role('link',name='Open console').click()
  page.locator('#sql').wait_for()
  act("run");page.locator('#output tbody').wait_for()
  if value!='cache/demo':
   act('explain');expect(page.locator('#output p')).to_contain_text('Limit' if value.startswith("orders") else 'Access' if value.startswith('inventory') else 'SCAN')
  act("save");expect(page.locator('#notice')).to_have_text('Saved.')
  if 'Add' in page.locator('[data-act=favorite]').inner_text():
   act("favorite");expect(page.locator('[data-act=favorite]')).to_contain_text("Remove")
  page.get_by_role('link',name='Browse rows').click()
  page.locator('#output tbody').wait_for()
 tab("favorites")
 assert page.locator("#page tbody tr").count()>=12
 tab('advisor')
 if page.locator('[data-act=dismiss]').count():
  act("dismiss");page.locator("dialog input").fill("Synthetic review");page.locator("dialog .primary").click()
  page.locator('[data-act=reopen]').first.wait_for()
  act("reopen");page.locator("dialog input").fill("Test complete");page.locator("dialog .primary").click()
  expect(page.locator('#notice')).to_have_text('Saved.')
 tab("audit")
 page.locator('#history').fill('export')
 with page.expect_download() as dl:act('exportaudit')
 assert len(json.loads(dl.value.path().read_bytes()))>0
 tab("overview")
 act('theme');expect(page.locator('#notice')).to_have_text('Saved.')
 capture("theme")
 act('theme');expect(page.locator('#notice')).to_have_text('Saved.')
 page.keyboard.press('Tab')
 assert page.evaluate('document.activeElement!==document.body')
 act('logout');page.locator('#signin').wait_for()
 record={"views":views,"counts":totals,"errors":errors,"httpErrors":net}
 (dest/'checks.json').write_text(json.dumps(record,indent=2))
 print(label,record,flush=True)
 assert not errors and not net
 page.close()
with sync_playwright() as pw:
 pem=sp.run(["openssl","x509","-pubkey","-noout"],input=get("atlas-tls","tls.crt").encode(),capture_output=True,check=True).stdout
 der=sp.run(["openssl","pkey","-pubin","-outform","DER"],input=pem,capture_output=True,check=True).stdout
 pin=base64.b64encode(hashlib.sha256(der).digest()).decode()
 b=pw.chromium.launch(args=["--no-sandbox","--ignore-certificate-errors-spki-list="+pin])
 for port in (haPort,singlePort):
  for mobile in (False,True):matrix(b,port,mobile)
 b.close()
