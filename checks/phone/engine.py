# Runs the real Android engine (arm64, through qemu) or a native build: engine.py <bin> <datadir> <port>; plays Android's part (DNS).
import subprocess,sys,json,base64,socket,threading,os
b,d,port=sys.argv[1:4]
cmd=[b] if not b.endswith('.so') else ['qemu-aarch64-static','/usr/aarch64-linux-gnu/lib/ld-linux-aarch64.so.1',b]
os.makedirs(d+'/c',exist_ok=True)
p=subprocess.Popen(cmd,stdin=subprocess.PIPE,stdout=subprocess.PIPE,text=True,bufsize=1)
p.stdin.write(json.dumps(dict(data=d,cache=d+'/c',token='t'*40,secret=base64.b64encode(b'k'*32).decode(),port=int(port),zone='Asia/Kolkata',dns=True))+'\n');p.stdin.flush()
def stop():
    sys.stdin.read(); p.stdin.close()
threading.Thread(target=stop,daemon=True).start()
for l in p.stdout:
    print(l,end='',flush=True)
    if l.startswith('DNS '):
        _,i,h=l.split()
        try: a=','.join({x[4][0] for x in socket.getaddrinfo(h,80)})
        except Exception: a=''
        p.stdin.write(f'DNS {i} {a}\n');p.stdin.flush()
print('exit',p.wait())
