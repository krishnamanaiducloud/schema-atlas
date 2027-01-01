"""Local TLS passthrough. Follow ready pods so a stale port-forward never owns the public lab URL."""
from databases import *
import os
haPort=int(os.environ.get("LAB_HA_PORT","18186"))
singlePort=int(os.environ.get("LAB_SINGLE_PORT","18187"))
import socket,threading,signal,select,socketserver
processes={}
active={haPort:[],singlePort:[]}
class Relay(socketserver.BaseRequestHandler):
 def handle(self):
  try:
   ports=active[self.server.server_address[1]]
   if not ports:return
   with socket.create_connection(("127.0.0.1",secrets.choice(ports)),timeout=3) as backend:
    backend.settimeout(40);self.request.settimeout(40)
    while True:
     read,_,_=select.select([self.request,backend],[],[],45)
     if not read:return
     for src in read:
      block=src.recv(65536)
      if not block:return
      (backend if src is self.request else self.request).sendall(block)
  except OSError:return
class Server(socketserver.ThreadingTCPServer):
 allow_reuse_address=True
 daemon_threads=True
def serve():
 def stop(*_):
  for p,_ in processes.values():
   if p.poll() is None:p.terminate()
  raise SystemExit()
 signal.signal(signal.SIGTERM,stop)
 for port in active:
  srv=Server(("127.0.0.1",port),Relay)
  threading.Thread(target=srv.serve_forever,daemon=True).start()
 try:
  while True:
   raw=kube("get","pods","-l","app.kubernetes.io/name=schema-atlas","-o","json",optional=True)
   if not raw:time.sleep(2);continue
   pods=json.loads(raw)["items"]
   current={}
   for obj in pods:
    meta=obj["metadata"];name=meta["name"];app=meta["labels"]["app.kubernetes.io/instance"]
    if app not in ("atlas-ha","atlas-single")or "deletionTimestamp"in meta or not all(x["ready"] for x in obj["status"].get("containerStatuses",[{"ready":False}])):continue
    current[name]=haPort if app=="atlas-ha" else singlePort
   for name in list(processes):
    if name not in current or processes[name][0].poll()!=None:
     p,_=processes.pop(name)
     if p.poll() is None:p.terminate()
     p.wait(timeout=5)
   for name in current:
    if name in processes:continue
    with socket.socket()as sock:
     sock.bind(("127.0.0.1",0));port=sock.getsockname()[1]
    p=sp.Popen(["kubectl","--context",context,"-n",ns,"port-forward","--address=127.0.0.1","pod/"+name,f"{port}:8080"],stdout=sp.DEVNULL,stderr=sp.DEVNULL)
    processes[name]=(p,port)
   time.sleep(.4)
   for local in active:active[local]=[port for name,(p,port)in processes.items() if current.get(name)==local and p.poll() is None]
   time.sleep(1.6)
 finally:stop()
if __name__=="__main__":serve()
