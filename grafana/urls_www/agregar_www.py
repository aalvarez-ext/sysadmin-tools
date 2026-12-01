#!/usr/bin/env python3
# Agrega las 7 URLs de www.boletincomercial.cl al job monitoreo_urls, sondeadas por la VIP
# interna 10.69.69.11 (las IPs públicas no son alcanzables desde la red del servidor central).
# Corre en el servidor central como usuariopdm. Fija www -> 10.69.69.11 solo dentro del
# contenedor blackbox_exporter (extra_hosts), así las URLs, el SNI y las redirecciones quedan
# iguales. Respalda compose y targets; si algo falla, restaura y recrea Blackbox.
import json, os, re, shutil, subprocess, sys, time
os.environ["XDG_RUNTIME_DIR"] = "/run/user/%d" % os.getuid()
BASE = "/home/usuariopdm/monitoreo"
os.chdir(BASE)
TS = time.strftime("%Y%m%d%H%M%S")
HOST, VIP = "www.boletincomercial.cl", "10.69.69.11"
ENTRADA = '"%s:%s"' % (HOST, VIP)
URLS = [  # (url, nombre_web, aplicacion)
    ("https://www.boletincomercial.cl/acl", "bo.aclinfocom", "bo_infocom_acl_angular"),
    ("https://www.boletincomercial.cl/avisopago", "avisopago - aclboletin", "bo_aviso_pago_angular"),
    ("https://www.boletincomercial.cl/cartera.propia", "man.tcartera", "angular-cartera"),
    ("https://www.boletincomercial.cl/portalempresasbic/", "app-portal-empresas", "app-portal-empresas"),
    ("https://www.boletincomercial.cl/portalempresaspersonas/login", "app-portal-empresas-personas", "app-portal-empresas-personas"),
    ("https://www.boletincomercial.cl/portalpersonasbic/login", "app-portal-personas", "app-portal-personas"),
    ("https://www.boletincomercial.cl/boletincomercial/home", "sitio_publico", "sitio_publico_angular"),
]

def sh(cmd, check=True):
    r = subprocess.run(cmd, shell=True, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, universal_newlines=True)
    if check and r.returncode: raise RuntimeError("%s\n%s" % (cmd, r.stdout[-1500:]))
    return r.stdout

def montaje(cont, destino):
    for m in json.loads(sh("podman inspect %s" % cont))[0]["Mounts"]:
        if m["Destination"] == destino: return m["Source"]
    raise RuntimeError("no encuentro el montaje de %s en %s" % (destino, cont))

def escribir(path, texto):
    with open(path, "w") as fh: fh.write(texto)   # misma inode: el bind mount lo ve

def extra_hosts_actual():
    return sh("podman inspect blackbox_exporter --format '{{.HostConfig.ExtraHosts}}'", check=False).strip()

def recrear_blackbox():
    out = sh("podman-compose -f %s up -d --force-recreate --no-deps blackbox_exporter 2>&1" % COMPOSE, check=False)
    if VIP not in extra_hosts_actual() and "extra_hosts" in open(COMPOSE).read():
        print("   (--force-recreate no aplicó; bajo y subo el contenedor)")
        sh("podman stop blackbox_exporter; podman rm -f blackbox_exporter", check=False)
        out += sh("podman-compose -f %s up -d --no-deps blackbox_exporter 2>&1" % COMPOSE, check=False)
    for _ in range(20):
        time.sleep(2)
        if sh("curl -s -o /dev/null -w '%{http_code}' http://127.0.0.1:9115/-/healthy", check=False) == "200": return
    raise RuntimeError("Blackbox no quedó sano tras recrearlo:\n" + out[-1500:])

def sonda(url):
    m = sh("curl -s --max-time 20 'http://127.0.0.1:9115/probe?module=http_2xx&target=%s'" % url, check=False)
    ok = re.search(r"^probe_success (\S+)", m, re.M)
    st = re.search(r"^probe_http_status_code (\S+)", m, re.M)
    return (ok and ok.group(1) == "1"), (st.group(1) if st else "?")

COMPOSE = os.path.join(BASE, "podman-compose.yaml")
if not os.path.exists(COMPOSE):
    wd = sh("podman inspect blackbox_exporter --format '{{index .Config.Labels \"com.docker.compose.project.working_dir\"}}'").strip()
    for n in ("podman-compose.yaml", "podman-compose.yml", "docker-compose.yaml", "docker-compose.yml", "compose.yaml"):
        if os.path.exists(os.path.join(wd, n)): COMPOSE = os.path.join(wd, n); break
TGT = montaje("prometheus", "/etc/prometheus/targets_urls.json")
print("compose:", COMPOSE); print("targets:", TGT)
BAK = {p: "%s.bak-www-%s" % (p, TS) for p in (COMPOSE, TGT)}
for p, b in BAK.items(): shutil.copy2(p, b)
print("respaldos: *.bak-www-%s" % TS)

def restaurar(motivo):
    print("!! %s\n!! restauro compose y targets y recreo Blackbox" % motivo)
    for p, b in BAK.items(): shutil.copyfile(b, p)
    try: recrear_blackbox()
    except Exception as ex: print("!! además falló recrear Blackbox:", ex)
    sys.exit(1)

try:
    # 1) compose: extra_hosts en el servicio blackbox_exporter
    lineas = open(COMPOSE).read().split("\n")
    i = next(k for k, l in enumerate(lineas) if re.match(r"^\s+blackbox_exporter:\s*$", l))
    ind_srv = len(lineas[i]) - len(lineas[i].lstrip())
    fin = next((k for k in range(i + 1, len(lineas)) if lineas[k].strip() and
                len(lineas[k]) - len(lineas[k].lstrip()) <= ind_srv), len(lineas))
    bloque = lineas[i + 1:fin]
    ind = min(len(l) - len(l.lstrip()) for l in bloque if l.strip())
    if any(VIP in l for l in bloque):
        print("compose: extra_hosts ya presente, no lo toco")
    elif any(l.strip().startswith("extra_hosts:") for l in bloque):
        raise RuntimeError("blackbox_exporter ya tiene otro extra_hosts; revisar a mano")
    else:
        lineas[i + 1:i + 1] = [" " * ind + "extra_hosts:", " " * (ind + 2) + "- " + ENTRADA]
        escribir(COMPOSE, "\n".join(lineas))
        import yaml
        srv = yaml.safe_load(open(COMPOSE))["services"]["blackbox_exporter"]
        assert srv["extra_hosts"] == ["%s:%s" % (HOST, VIP)], srv.get("extra_hosts")
        print("compose: agregado extra_hosts %s en blackbox_exporter" % ENTRADA)
    # 2) recrear Blackbox y verificar que resuelve www a la VIP
    recrear_blackbox()
    print("blackbox ExtraHosts:", extra_hosts_actual())
    if VIP not in extra_hosts_actual(): raise RuntimeError("el contenedor no quedó con www -> %s" % VIP)
    # 3) sondas de prueba por el propio Blackbox antes de tocar los targets
    malas = []
    for url, _, _ in URLS:
        ok, st = sonda(url); print("   sonda %-62s http=%s %s" % (url, st, "OK" if ok else "FALLA"))
        if not ok: malas.append(url)
    for url in ("https://intranet.boletincomercial.cl/bo.protesto",):
        ok, st = sonda(url); print("   control %-60s http=%s %s" % (url, st, "OK" if ok else "FALLA"))
        if not ok: malas.append(url)
    if malas: raise RuntimeError("sondas con falla: %s" % ", ".join(malas))
    # 4) targets_urls.json: agregar las 7 (sin duplicar)
    t = json.load(open(TGT))
    ya = {u for e in t for u in e.get("targets", [])}
    nuevos = 0
    for url, nombre, app in URLS:
        if url in ya: print("   ya estaba:", url); continue
        t.append({"targets": [url], "labels": {"aplicacion": app, "nombre_web": nombre, "red": "Internet",
                  "entorno": "produccion", "tipo": "web", "via": VIP}})
        nuevos += 1
    escribir(TGT, json.dumps(t, indent=2, ensure_ascii=False) + "\n")
    json.load(open(TGT))
    print("targets: %d URLs nuevas (total %d)" % (nuevos, sum(len(e.get("targets", [])) for e in t)))
except Exception as ex:
    restaurar("error: %s" % ex)

# 5) esperar a que Prometheus recargue el file_sd (30 s) y verificar
q = "count by (red) (probe_success{job=\"monitoreo_urls\"})"
for _ in range(12):
    time.sleep(10)
    r = json.loads(sh("curl -s -G http://127.0.0.1:9090/api/v1/query --data-urlencode 'query=%s'" % q, check=False) or "{}")
    res = {x["metric"].get("red", "?"): x["value"][1] for x in r.get("data", {}).get("result", [])}
    if res.get("Internet") == str(len(URLS)): break
print("Prometheus, URLs por red:", res)
if res.get("Internet") != str(len(URLS)):
    print("!! Prometheus todavía no muestra las %d URLs de Internet; revisar targets en http://127.0.0.1:9090/targets" % len(URLS))
    sys.exit(2)
print("LISTO (respaldos *.bak-www-%s)" % TS)
