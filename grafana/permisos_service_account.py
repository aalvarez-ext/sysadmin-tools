import json, subprocess, os, sys
cfg = json.load(open(os.path.expanduser("~/.claude.json")))["mcpServers"]["grafana"]
p = subprocess.Popen([cfg["command"]] + cfg["args"], stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=subprocess.PIPE, env=dict(os.environ, **cfg["env"]), text=True)
def send(m): p.stdin.write(json.dumps(m)+"\n"); p.stdin.flush()
def recv(i):
    while True:
        l = p.stdout.readline()
        if not l: print("EOF", p.stderr.read()[-1000:]); sys.exit(1)
        m = json.loads(l)
        if m.get("id") == i: return m
send({"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"t","version":"1"}}}); recv(1)
send({"jsonrpc":"2.0","method":"notifications/initialized"})
for i,ep in enumerate(["/api/access-control/user/permissions"], start=5):
    send({"jsonrpc":"2.0","id":i,"method":"tools/call","params":{"name":"grafana_api_request","arguments":{"method":"GET","endpoint":ep}}})
    r=json.loads(recv(i)["result"]["content"][0]["text"])["data"]; print(ep, [k for k in r if k.split(":")[0] in ("dashboards","datasources","folders","users","teams","serviceaccounts","org.users","alert.rules","orgs") and k.split(":")[1] in ("write","create","delete","add")] if isinstance(r,dict) else r)
p.terminate()
