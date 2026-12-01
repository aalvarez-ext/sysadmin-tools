"""Ejecuta cada consulta de un dashboard (variables = todos) y muestra cuántas series devuelve."""
import json, re, subprocess, sys, urllib.parse
d = json.load(open(sys.argv[1]))["dashboard"]; args, names = [], []
for p in d["panels"]:
    for t in p.get("targets", []):
        e = re.sub(r"\$\w+", ".*", t["expr"])
        if p["type"] == "logs":
            args += ["grafana_api_request", json.dumps({"method": "GET", "endpoint": "/api/datasources/proxy/uid/dg4oh4nqnkt8ge/loki/api/v1/query_range?limit=5&since=1h&query=" + urllib.parse.quote(e), "jq": "[.data.result[]]|length"})]
        else:
            args += ["query_prometheus", json.dumps({"datasourceUid": "fg4oh13bohz40a", "queryType": "instant", "endTime": "now", "expr": e})]
        names.append("%s [%s]" % (p["title"], t["refId"]))
out = subprocess.run(["timeout", "400", "python3", "mcp_call.py", *args], capture_output=True, text=True).stdout
for n, b in zip(names, re.split(r"^===== ", out, flags=re.M)[1:]):
    body = b.partition("\n")[2].strip()
    try:
        j = json.loads(body); r = j.get("data", j); r = r.get("result", r) if isinstance(r, dict) else r
        c = len(r) if isinstance(r, list) else r
    except Exception:
        c = "ERR " + body[:90]
    print("%5s  %s" % (c, n))
