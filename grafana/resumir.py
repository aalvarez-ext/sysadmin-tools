import sys, json, re
blocks = re.split(r"^===== ", sys.stdin.read(), flags=re.M)[1:]
for b in blocks:
    head, _, body = b.partition("\n"); tool = head.split()[0]
    try: d = json.loads(body)
    except Exception: print(head[:200], "->", body.strip()[:400]); continue
    if tool == "alerting_rules_read":
        for r in d: print(f"  RULE {r['rule_group']:24} {r['title']:32} {r['state']:8} {r['health']}")
    elif tool == "query_prometheus":
        print("QUERY", json.loads(head[len(tool)+1:])["expr"][:90])
        res = d.get("data", d) if isinstance(d, dict) else d
        if isinstance(res, dict): res = res.get("result", res)
        for s in (res if isinstance(res, list) else [res]):
            if isinstance(s, dict) and "metric" in s:
                v = s.get("value") or s.get("values")
                print("   ", {k: s["metric"].get(k) for k in s["metric"] if k in ("job","instance","name","ase_instance","nombre_web")}, v[-1] if isinstance(v, list) else v)
            else: print("   ", json.dumps(s)[:300])
    else: print(tool, json.dumps(d)[:300])
