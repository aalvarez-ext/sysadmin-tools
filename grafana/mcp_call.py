"""Cliente mínimo del MCP de Grafana. Uso: python3 mcp_call.py '<tool>' '<json args>' [...pares]"""
import json, subprocess, os, sys
cfg = json.load(open(os.path.expanduser("~/.claude.json")))["mcpServers"]["grafana"]
p = subprocess.Popen([cfg["command"]] + cfg["args"], stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=subprocess.DEVNULL, env=dict(os.environ, **cfg["env"]), text=True)
def send(m): p.stdin.write(json.dumps(m) + "\n"); p.stdin.flush()
def recv(i):
    while True:
        m = json.loads(p.stdout.readline())
        if m.get("id") == i: return m
send({"jsonrpc":"2.0","id":0,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"cli","version":"1"}}}); recv(0)
send({"jsonrpc":"2.0","method":"notifications/initialized"})
a = sys.argv[1:]
for i in range(0, len(a), 2):
    send({"jsonrpc":"2.0","id":i+1,"method":"tools/call","params":{"name":a[i],"arguments":json.loads(a[i+1])}})
    r = recv(i+1); res = r.get("result") or r.get("error")
    txt = "\n".join(c.get("text","") for c in res.get("content",[])) if isinstance(res, dict) and "content" in res else json.dumps(res)
    print(f"===== {a[i]} {a[i+1]}\n{txt}\n")
p.terminate()
