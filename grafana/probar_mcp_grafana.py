import json, subprocess, os, sys
cfg = json.load(open(os.path.expanduser("~/.claude.json")))["mcpServers"]["grafana"]
exe = "/mnt/c/tools/mcp-grafana/mcp-grafana.exe"
env = dict(os.environ, **cfg["env"]); env["WSLENV"] = "GRAFANA_URL:GRAFANA_SERVICE_ACCOUNT_TOKEN"
p = subprocess.Popen([exe] + cfg["args"], stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=subprocess.PIPE, env=env, text=True)
def send(m): p.stdin.write(json.dumps(m)+"\n"); p.stdin.flush()
def recv(i):
    while True:
        l = p.stdout.readline()
        if not l: print("EOF; stderr:", p.stderr.read()[-1500:]); sys.exit(1)
        m = json.loads(l)
        if m.get("id") == i: return m
send({"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"test","version":"1"}}})
r = recv(1); print("server:", r.get("result",{}).get("serverInfo"))
send({"jsonrpc":"2.0","method":"notifications/initialized"})
send({"jsonrpc":"2.0","id":2,"method":"tools/list"})
tools = [t["name"] for t in recv(2)["result"]["tools"]]; print(len(tools), "tools:", ", ".join(tools))
for i,(name,args) in enumerate([("list_datasources",{}),("search_dashboards",{"query":""})], start=3):
    if name in tools:
        send({"jsonrpc":"2.0","id":i,"method":"tools/call","params":{"name":name,"arguments":args}})
        print(f"\n== {name}:", json.dumps(recv(i).get("result", "?"))[:1200])
p.terminate()
