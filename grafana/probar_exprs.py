import sys, json, re
for b in re.split(r"^===== ", sys.stdin.read(), flags=re.M)[1:]:
    head, _, body = b.partition("\n"); a = json.loads(head.split(" ", 1)[1])
    if "expr" not in a:
        print("REGLA DISCO ACTUAL:", body.strip()[:400]); continue
    try: d = json.loads(body)
    except Exception:
        print(a["expr"][:70], "->", body[:120]); continue
    r = d.get("data", d); r = r.get("result", r) if isinstance(r, dict) else r
    r = r if isinstance(r, list) else []
    print(f"{len(r):3} series  <- {a['expr'][:95]}")
    for s in r[:5]:
        print("        ", {k: v for k, v in s["metric"].items() if k in ("instance","demonio","bloqueo","entrada","script","cola","mountpoint")})
