import json,re,time
from http.server import *
class H(BaseHTTPRequestHandler):
    def log_message(s,*a):pass
    def out(s,o):
        b=json.dumps(o).encode();s.send_response(200);s.send_header('content-type','application/json');s.send_header('content-length',str(len(b)));s.end_headers();s.wfile.write(b)
    def do_GET(s): s.out({'data':[{'id':'pretend:7b'}]})
    def do_POST(s):
        q=json.loads(s.rfile.read(int(s.headers['content-length'])));u=q['messages'][-1]['content'];time.sleep(.4)
        t='\n\n'.join(f'[[{n}]] EN {x}' for n,x in re.findall(r'(?m)^\[\[(\d+)\]\] (.*)$',u)) or 'Working'
        s.out({'choices':[{'message':{'role':'assistant','content':t},'finish_reason':'stop'}]})
ThreadingHTTPServer(('127.0.0.1',11999),H).serve_forever()
