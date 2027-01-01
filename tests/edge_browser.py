"""Browser-only advisor evidence fixtures. Never send synthetic observations to a backend."""
from pathlib import Path
from cluster import get,haPort,out
import subprocess as sp,hashlib,base64,json
from playwright.sync_api import sync_playwright,expect
dest=out/"edge-browser"
dest.mkdir(parents=True,exist_ok=True)
def shot(p,label):
 p.screenshot(path=dest/(label+".png"),full_page=True)
with sync_playwright()as pw:
 pem=sp.run(["openssl","x509","-pubkey","-noout"],input=get("atlas-tls","tls.crt").encode(),capture_output=True,check=True).stdout
 der=sp.run(["openssl","pkey","-pubin","-outform","DER"],input=pem,capture_output=True,check=True).stdout
 pin=base64.b64encode(hashlib.sha256(der).digest()).decode()
 b=pw.chromium.launch(args=["--no-sandbox","--ignore-certificate-errors-spki-list="+pin])
 p=b.new_page(viewport={"width":1400,"height":920},timezone_id="Asia/Kolkata",locale="en-IN")
 p.set_default_timeout(9000)
 errors=[]
 p.on("pageerror",lambda e:errors.append(e.name))
 p.on("console",lambda e:errors.append(e.type) if e.type=="error" else None)
 p.on("response",lambda r:errors.append(r.status) if r.status>=400 else None)
 p.goto(f"https://localhost:{haPort}/")
 p.locator("[name=user]").fill("operator")
 p.locator("[name=password]").fill(get("lab-browser","operator"))
 p.locator("#login button").click()
 p.locator("#page .grid").wait_for()
 assert p.evaluate("!localStorage.length && !sessionStorage.length && !document.cookie")
 p.locator("nav [data-view=advisor]").click()
 p.locator("[data-act=reviewed]").first.click()
 expect(p.get_by_role("dialog")).to_have_accessible_name("reviewed finding")
 p.locator("dialog input").fill("Synthetic review తెలుగు ✓")
 shot(p,"operator-dialog")
 p.locator("dialog .primary").click()
 expect(p.locator("#notice")).to_have_text("Saved.")
 expect(p.locator("#page")).to_contain_text("External change recorded")
 p.locator("[data-act=reopen]").first.click()
 p.locator("dialog input").fill("End review")
 p.locator("dialog .primary").click()
 expect(p.locator("#notice")).to_have_text("Saved.")
 p.context.set_offline(True)
 p.locator("[data-act=refresh]").first.click()
 expect(p.locator("#notice")).to_contain_text("offline")
 shot(p,"offline")
 p.context.set_offline(False)
 p.locator("[data-act=refresh]").first.click()
 expect(p.locator("#notice")).to_have_text("")
 results=p.evaluate("""() => {
 const old={state,reports,previousReports,current,object,filter};
 const demo={ID:'lab',Type:'postgres',TLS:true,Spec:{Example:'SELECT * FROM {object}'}};
 const obj={Name:'orders',Database:'lab',Count:4000,Bytes:9000000,Fields:['id','తెలుగు <&>'],Indexes:[{Name:'oldIdx',Valid:true,Scans:0,Keys:['a']},{Name:'dupe',Valid:true,Scans:8,Keys:['a']}]};
 try{
  state={...state,Targets:[demo],Audit:[],Decisions:{}};
  current=null; object=''; filter=''; previousReports={}; reports={lab:{Objects:[],Metrics:{}}};
  const noData=findings().length;
  reports.lab={Objects:[obj],Members:[{Lag:10000}],Metrics:{StatsAgeDays:1,Connections:1,MaxConnections:10}};
  const neutral=findings().map(f=>f.title);
  previousReports={lab:{Objects:[{...obj,Fields:['id'],Bytes:1024}]}};
  Object.assign(reports.lab,{Backup:'Overdue',Metrics:{LockWaits:3,Connections:91,MaxConnections:100,StatsAgeDays:90}});
  const e={Target:'lab',Object:'orders',Action:'read',Result:'Completed',Plan:'Sort → Seq Scan',Field:'region',Fingerprint:'demo',At:1700000000,MS:500};
  state.Audit=[e,{...e,Result:'Request Entity Too Large'}];
  state.Targets.push({ID:'docs',Type:'mongodb',TLS:true});
  reports.docs={Members:[{Name:'secondary',Lag:11000}]};
  const all=findings();
  const complete=all.every(f=>['evidence','confidence','risk','change','rollback','verify'].every(k=>!!f[k]));
  const summary=reviewSummary({id:'lab/demo'},{Status:'reviewed',Reason:'test',Samples:3,BaselineMS:750,ReviewedAt:1600000000});
  const panel=document.createElement('section');panel.id='fixture';panel.innerHTML='<h1>Synthetic advisor fixtures</h1>'+advisor();
  document.querySelector('#page').replaceChildren(panel);
  return {noData,neutral,titles:all.map(f=>f.title),complete,summary};
 }finally{({state,reports,previousReports,current,object,filter}=old)}
}""")
 assert not results["noData"] and results["complete"] and results["neutral"]==["Overlapping index keys"],results
 assert "750 ms" in results["summary"] and "500 ms" in results["summary"]
 assert len(set(results["titles"]))>=11,results
 shot(p,"advisor-fixtures")
 p.reload();p.locator("nav a").first.wait_for()
 p.locator("[data-act=logout]").first.click()
 p.locator("#signin").wait_for()
 assert not errors,errors
 (dest/"checks.json").write_text(json.dumps(results,indent=2))
 print("Offline recovery, operator decisions, storage, labels and advisor fixtures passed",len(results["titles"]))
 b.close()
