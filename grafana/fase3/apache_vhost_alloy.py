#!/usr/bin/env python3
# Corrige en Alloy la etiqueta vhost del log monitoreo_tiempos_log (testapacheuno, 25-11-2026).
# %v no sirve en algunos vhosts sin ServerName propio, así que el nombre se calcula con el puerto (%p) y la IP (%a):
#   127.0.0.1                    -> monitoreo-interno  (scrape de Alloy a /server-status)
#   10.69.69.4 / 10.69.69.6      -> chequeo-a10        (health monitor del A10; el tráfico real entra por .5)
#   puerto 10443/17443/18443/19443 -> vhost único de ese puerto
#   "testapacheuno" en el 443    -> desarrollo.boletincomercial.cl (vhost por defecto de 192.168.221.23:443)
#   resto                        -> el %v original
# Las líneas con el formato antiguo (sin puerto ni IP) quedan con su %v. Idempotente.
import re, sys

p = sys.argv[1]
s = open(p).read()
if 'source   = "vhost"' in s:
    print("CAMBIOS: ninguno (ya aplicado)"); sys.exit(0)

ini = s.find('loki.process "tiempos_apache"')
if ini < 0:
    sys.exit('ERROR: no encuentro loki.process "tiempos_apache"')

# 1) Expresión: capturar puerto, IP y X-Forwarded-For (opcionales, para aceptar líneas antiguas)
viejas = [r'(?P<method>\\S+)(?: .*)?$"', r'(?P<method>\\S+)$"']
nueva = r'(?P<method>\\S+)(?: (?P<port>\\d+) (?P<ip>\\S+) \"(?P<xff>[^\"]*)\")?(?: .*)?$"'
for v in viejas:
    i = s.find(v, ini)
    if i >= 0:
        s = s[:i] + nueva + s[i + len(v):]
        break
else:
    sys.exit("ERROR: no encuentro la expresión esperada del método en tiempos_apache")

# 2) Plantilla que recalcula vhost, antes de la plantilla de "codigo" (y por lo tanto antes de stage.labels)
m = re.compile(r'\n([ \t]*)stage\.template \{\s*\n\s*source\s*=\s*"codigo"').search(s, ini)
if not m:
    sys.exit('ERROR: no encuentro stage.template de "codigo" en tiempos_apache')
ind = m.group(1)
plantilla = (
    '{{ $v := or .vhost "" }}{{ $ip := or .ip "" }}{{ $p := or .port "" }}'
    '{{ if eq $ip "127.0.0.1" }}monitoreo-interno'
    '{{ else if eq $ip "10.69.69.4" "10.69.69.6" }}chequeo-a10'
    '{{ else if eq $p "10443" }}pruebaconsulta.boletincomercial.cl'
    '{{ else if eq $p "17443" }}testingtransunion.boletincomercial.cl'
    '{{ else if eq $p "18443" }}testingsinacofi.boletincomercial.cl'
    '{{ else if eq $p "19443" }}testingequifax.boletincomercial.cl'
    '{{ else if and (eq $v "testapacheuno") (eq $p "443") }}desarrollo.boletincomercial.cl'
    '{{ else }}{{ $v }}{{ end }}'
)
bloque = (
    f'\n{ind}// Nombre real del vhost (%v no sirve en vhosts sin ServerName): ver fase3/apache_vhost_alloy.py\n'
    f'{ind}stage.template {{\n'
    f'{ind}  source   = "vhost"\n'
    f'{ind}  template = `{plantilla}`\n'
    f'{ind}}}\n'
)
s = s[:m.start()] + bloque + s[m.start():]
open(p, "w").write(s)
print("CAMBIOS: expresión con puerto/IP/XFF + plantilla de vhost")
