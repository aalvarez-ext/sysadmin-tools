"""Prueba en seco: ejecuta la consulta A de cada regla y aplica su umbral; muestra qué dispararía y si conserva entorno."""
import glob, json, re, subprocess, yaml
args, meta = [], []
for f in sorted(glob.glob("alertas/provisioning/reglas-*.yaml")):
    for g in yaml.safe_load(open(f))["groups"]:
        for r in g["rules"]:
            e = [d["model"]["expr"] for d in r["data"] if d["model"].get("expr")][0]
            if r.get("record"):
                ev = {"type": "gt", "params": [-1e18]}   # grabación: se cuenta cuántas series produce
            else:
                ev = [d["model"]["conditions"][0]["evaluator"] for d in r["data"] if d["model"].get("type") == "threshold"][0]
            args += ["query_prometheus", json.dumps({"datasourceUid": "fg4oh13bohz40a", "queryType": "instant", "endTime": "now", "expr": e})]
            meta.append((g["name"], r["title"], ev))
out = subprocess.run(["timeout", "600", "python3", "mcp_call.py", *args], capture_output=True, text=True).stdout
for (grp, t, ev), b in zip(meta, re.split(r"^===== ", out, flags=re.M)[1:]):
    body = b.partition("\n")[2]
    try:
        res = json.loads(body).get("data", [])
    except Exception:
        print(f"!! {t}: {body[:200]}"); continue
    if isinstance(res, dict): res = res.get("result", [])
    op, th = ev["type"], ev["params"][0]
    hit = [s for s in res if (float(s["value"][1]) > th if op == "gt" else float(s["value"][1]) < th)]
    sin = sum(1 for s in res if "entorno" not in s["metric"])
    det = ", ".join(sorted({f'{s["metric"].get("instance","")}{"/"+s["metric"].get("name","") if s["metric"].get("name") else ""}{"/"+s["metric"].get("mountpoint","") if s["metric"].get("mountpoint") else ""}[{s["metric"].get("entorno","?")}]' for s in hit}))[:160]
    print(f"{grp:22} {t:30} series={len(res):3} dispara={len(hit):2} sin_entorno={sin}  {det}")
