"""Exercise actual ClusterIP paths throughout Helm upgrade and rollback in the synthetic lab."""
import json,os,secrets,subprocess as sp,tempfile,time
from pathlib import Path
from lifecycle import helm,root,ns,context,kube,check,psql,secret,get
assert context.startswith("kind-") and ns.startswith("schema-atlas-edge")
def kc(*args,stdin=None,t=None):
 return kube(*args,data=stdin)
def run(label,args,wd=None,t=140):
 sp.run(args,check=True,timeout=t,cwd=wd,stdout=sp.DEVNULL)
def rolling(lab):
 pub=Path(os.environ["EVIDENCE"])
 release="rolling-"+secrets.token_hex(4)
 code=(root/"tests/rolloutprobe/main.go").read_text()
 chart=os.environ.get("LAB_CHART",str(root/"charts/schema-atlas"))
 db="test_"+secrets.token_hex(6)
 psql("create database "+db+" owner atlas_meta")
 url=get("atlas-metadata","url")
 assert "/atlas_meta?" in url
 secret(release,url=url.replace("/atlas_meta?","/"+db+"?"))
 opts=["-f",root/"profiles/demo.yaml","-f",root/"profiles/ha.yaml","--set","metadataSecret="+release]
 if os.getenv("LAB_PUBLIC_DIGEST"):
  opts+=["--set","image.digest="+os.environ["LAB_PUBLIC_DIGEST"]+",image.pullPolicy=Always"]
 else:
  opts+=["--set","image.repository=local/schema-atlas,image.tag="+os.environ["LAB_IMAGE_TAG"]+",image.pullPolicy=Never"]
 helm("helm3","install",release,chart,*opts)
 ready=check(release,2,"start-queries")
 node=kc("get","pod",ready,"-o","jsonpath={.spec.nodeName}")
 cluster=context[5:]
 service=kc('get','service',release,'-o','jsonpath={.spec.clusterIP}')
 import ipaddress
 assert ipaddress.ip_address(service).is_private
 work=lab/(release+"-c");work.mkdir()
 (work/'relay.go').write_text(code.replace('TARGET',service))
 os.environ.update(CGO_ENABLED='0',GOMAXPROCS='3')
 run('relay-build',['go','build','-trimpath','-o','relay','relay.go'],wd=work)
 (work/'Dockerfile').write_text('FROM scratch\nCOPY --chmod=0555 relay /relay\nUSER 65532:65532\nENTRYPOINT ["/relay"]\n')
 local='local/atlas-session-probe:'+release+'-c'
 run('relay-image',['docker','build','--provenance=false','-t',local,'.'],wd=work)
 assert node.startswith(cluster+"-")
 run('relay-save',['docker','save',local,'-o',work/'relay.tar'])
 with (work/'relay.tar').open('rb') as f:
  proc=sp.run(['docker','exec','-i',node,'ctr','-n','k8s.io','images','import','-'],stdin=f,capture_output=True,timeout=60)
  assert not proc.returncode
 pod=release+'-client-c'
 c=dict(name='observer',image=local,imagePullPolicy='Never',securityContext=dict(allowPrivilegeEscalation=False,readOnlyRootFilesystem=True,capabilities=dict(drop=['ALL'])),resources=dict(requests=dict(cpu='10m',memory='8Mi'),limits=dict(cpu='150m',memory='32Mi')))
 o=dict(apiVersion='v1',kind='Pod',metadata=dict(name=pod,namespace=ns),spec=dict(nodeSelector={'kubernetes.io/hostname':node},automountServiceAccountToken=False,containers=[c],securityContext=dict(runAsNonRoot=True,runAsUser=65532,runAsGroup=65532,seccompProfile=dict(type="RuntimeDefault")),restartPolicy='Never'))
 o['spec']['volumes']=[dict(name='test',projected=dict(sources=[dict(secret=dict(name='lab-browser',items=[dict(key='viewer',path='viewer')])),dict(secret=dict(name='atlas-tls',items=[dict(key='tls.crt',path='ca')]))]))]
 c['volumeMounts']=[dict(name='test',mountPath='/test',readOnly=True)]
 kc('create','-f','-',stdin=json.dumps(o));kc('wait','pod/'+pod,'--for=condition=Ready','--timeout=45s',t=60)
 time.sleep(2)
 assert "started" in kc("logs",pod)
 timeline={}
 for action in ['upgrade','rollback']:
  timeline[action]=[int(time.time()*1000)]
  args=['helm3','-n',ns,'--kube-context','kind-'+cluster,action,release]+([chart,'--reuse-values','--set','limits.slowMs=128']if action=='upgrade' else ['1'])
  run('active-'+action,args+['--wait','--timeout','130s'],t=155)
  check(release,2,action+'-queries')
  timeline[action].append(int(time.time()*1000))
  time.sleep(3)
 kc('wait','pod/'+pod,'--for=jsonpath={.status.phase}=Succeeded','--timeout=110s',t=70)
 lines=kc('logs',pod).splitlines()
 assert lines[0]=='started' and lines[-1]=='finished'
 results=[(int(x),y)for x,y in (z.split()for z in lines[1:-1])]
 summary={a:sum(t0<=x<=t1 for x,y in results) for a,(t0,t1) in timeline.items()}
 bad=[x for x in results if x[1]!='ok']
 print('active',len(results),summary,len(bad),bad[:5])
 (pub/(pod+'.json')).write_text(json.dumps(dict(timeline=timeline,requests=results,failures=bad,counts=summary,session=True),indent=2))
 assert all(summary.values()) and not bad
 kc("delete","pod",pod,"--wait=true")
 helm("helm3","uninstall",release)
if __name__=="__main__":
 with tempfile.TemporaryDirectory()as temp:rolling(Path(temp))