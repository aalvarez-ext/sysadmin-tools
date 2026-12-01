import sys, json, re
from collections import Counter
for b in re.split(r"^===== ", sys.stdin.read(), flags=re.M)[1:]:
    head, _, body = b.partition("\n")
    try: d = json.loads(body)
    except Exception: print(head[:60], body[:300]); continue
    if head.startswith("alerting_rules_read"):
        print("REGLAS:", len(d), dict(Counter(r["rule_group"] for r in d)))
        for r in d:
            if r["rule_group"] == "servidores_batch" or r["title"] == "DiscoCasiLleno":
                print(f"   {r['title']:32} {r['state']:8} {r['health']}")
    else:
        print(json.dumps(d.get("data", d), ensure_ascii=False)[:1500])
