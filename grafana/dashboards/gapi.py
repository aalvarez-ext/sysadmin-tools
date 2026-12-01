"""Pequeño cliente sobre mcp_call.py para la API de Grafana (usado por los scripts de dashboards)."""
import json, subprocess, os
RAIZ = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
def api(method, endpoint, body=None, jq=None):
    a = {"method": method, "endpoint": endpoint}
    if body is not None: a["body"] = json.dumps(body, ensure_ascii=False); a["headers"] = {"Content-Type": "application/json"}
    if jq: a["jq"] = jq
    out = subprocess.run(["timeout", "120", "python3", os.path.join(RAIZ, "mcp_call.py"), "grafana_api_request", json.dumps(a, ensure_ascii=False)],
                         capture_output=True, text=True, cwd=RAIZ).stdout
    return json.loads(out.partition("\n")[2])
