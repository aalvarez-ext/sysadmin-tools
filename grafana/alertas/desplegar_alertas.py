#!/usr/bin/env python3
# Despliega alertas/provisioning en el servidor central (como usuariopdm). Respaldo completo,
# reemplazo de reglas/rutas/plantilla, reinicio de Grafana y restauración si algo falla.
import glob, os, shutil, subprocess, sys, tarfile, time
os.environ["XDG_RUNTIME_DIR"] = "/run/user/%d" % os.getuid()
D = "/home/usuariopdm/monitoreo/grafana/provisioning/alerting"
SRC = "/tmp/fase2"
TS = time.strftime("%Y%m%d%H%M%S")
R = "/home/usuariopdm/monitoreo/grafana/respaldo-alerting-fase2-%s.tgz" % TS
def sh(c): return subprocess.run(c, shell=True, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, universal_newlines=True).stdout
with tarfile.open(R, "w:gz") as t: t.add(D, arcname="alerting")
print("respaldo:", R)
def restaurar(m):
    print("!! %s: restauro el respaldo y reinicio Grafana" % m)
    for f in glob.glob(os.path.join(D, "*.yaml")): os.remove(f)
    with tarfile.open(R) as t: t.extractall(os.path.dirname(D))  # respaldo propio, ruta relativa "alerting/"
    sh("cd /home/usuariopdm/monitoreo && podman restart grafana"); sys.exit(1)
nuevos = sorted(glob.glob(os.path.join(SRC, "*.yaml")))
if len(nuevos) < 7: print("!! se esperaban al menos 7 archivos, hay", len(nuevos)); sys.exit(1)
if os.path.exists(os.path.join(D, "alert_rules.yaml")):
    shutil.move(os.path.join(D, "alert_rules.yaml"), R.replace(".tgz", "-alert_rules.yaml"))
for f in nuevos: shutil.copyfile(f, os.path.join(D, os.path.basename(f))); print("copiado", os.path.basename(f))
for f in glob.glob(os.path.join(D, "reglas-*.yaml")):          # retira grupos que ya no están en la fuente
    if os.path.basename(f) not in {os.path.basename(x) for x in nuevos}:
        os.remove(f); print("retirado", os.path.basename(f))
t0 = time.time()
print(sh("cd /home/usuariopdm/monitoreo && podman restart grafana").strip())
salud = "000"
for _ in range(30):                                   # hasta ~150 s
    time.sleep(5)
    salud = sh("curl -sk -o /dev/null -w '%{http_code}' https://127.0.0.1:3000/api/health")
    if salud == "200": break
time.sleep(10)
seg = int(time.time() - t0) + 5
log = sh("podman logs --since %ds grafana 2>&1" % seg).splitlines()   # solo desde el reinicio
errores = [l for l in log if ("level=error" in l or "lvl=eror" in l) and "provisioning" in l.lower()]
print("Grafana respondió en ~%d s" % (time.time() - t0 - 10))
print("salud:", salud); [print("  ", e[:300]) for e in errores[:8]]
if salud != "200" or errores: restaurar("Grafana no quedó sano o hubo errores de provisioning")
print("archivos en", D, ":", sorted(os.listdir(D)))
print("LISTO fase 2")
