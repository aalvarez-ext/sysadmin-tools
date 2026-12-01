import json, subprocess, re, sys
def call(*a):
    out = subprocess.run(["timeout","120","python3","mcp_call.py",*a],capture_output=True,text=True).stdout
    return [json.loads(b.partition("\n")[2]) for b in re.split(r"^===== ",out,flags=re.M)[1:]]
uids = call("grafana_api_request", json.dumps({"method":"GET","endpoint":"/api/search?type=dash-db","jq":"[.[].uid]"}))[0]["data"]
for u in uids:
    r = call("grafana_api_request", json.dumps({"method":"GET","endpoint":f"/api/dashboards/uid/{u}"}))[0]["data"]
    json.dump(r, open(f"fase1/respaldo-dashboards/{u}.json","w"), ensure_ascii=False)
    s = json.dumps(r["dashboard"], ensure_ascii=False)
    states = sorted(set(re.findall(r'state=~?\\"([^\\"]+)\\"', s))) if "node_systemd_unit_state" in s else []
    print(f"{u:34} v{r['dashboard'].get('version')}  entorno:{s.count('entorno'):2}  systemd:{s.count('node_systemd_unit_state')} {states}")
rules = call("grafana_api_request", json.dumps({"method":"GET","endpoint":"/api/v1/provisioning/alert-rules","jq":"[.[]|select(tostring|test(\"entorno|node_systemd\"))|.title]"}))[0]["data"]
print("reglas que usan entorno/systemd:", rules)
