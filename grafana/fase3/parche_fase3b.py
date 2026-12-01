#!/usr/bin/env python3
# Parche fase 3b (nodos Podman, idempotente): label "sonda" tcp/http y quitar el enmascarado de RUT
# (decisión del 24-11-2026: conservar el RUT en Loki). Con --beyla agrega el piloto beyla.ebpf.
import re, sys
p = sys.argv[1]; beyla = "--beyla" in sys.argv; s = open(p).read(); hechos = []
for tipo in ("tcp", "http"):
    blk = s.split('discovery.relabel "sondas_%s"' % tipo)
    if len(blk) < 2: continue
    cuerpo = blk[1].split("\n}\n")[0]
    if 'target_label = "sonda"' in cuerpo: continue
    old = '  rule {\n    target_label = "module"\n    replacement  = "%s_servicio"\n  }\n}' % tipo
    new = old[:-2] + '\n  rule {\n    target_label = "sonda"\n    replacement  = "%s"\n  }\n}' % tipo
    if s.count(old) == 1: s = s.replace(old, new); hechos.append("sonda=%s" % tipo)
m = re.search(r'\n  // RUT enmascarado[^\n]*\n  stage\.replace \{\n(?:    [^\n]*\n)*?  \}\n', s)
if m: s = s[:m.start()] + "\n" + s[m.end():]; hechos.append("sin enmascarado de RUT")
if beyla and 'beyla.ebpf "apps"' not in s:
    s += '''
// ==========================================
// FASE 3: PILOTO BEYLA (eBPF) - métricas RED por servicio sin tocar el código
//   Requiere: setcap ...+ip /usr/bin/alloy (ver Configuración Nodos Podman)
// ==========================================
beyla.ebpf "apps" {
  discovery {
    instrument {
      open_ports = "10000-13999"
    }
  }

  routes {
    unmatched = "heuristic"
  }

  metrics {
    features = ["application"]
  }
}

discovery.relabel "beyla" {
  targets = beyla.ebpf.apps.targets

  rule {
    target_label = "instance"
    replacement  = constants.hostname
  }

  rule {
    target_label = "job"
    replacement  = "beyla"
  }
}

prometheus.scrape "beyla" {
  targets         = discovery.relabel.beyla.output
  forward_to      = [prometheus.relabel.filtro_sistema.receiver]
  scrape_interval = "30s"
}
'''
    hechos.append("beyla.ebpf (piloto)")
open(p, "w").write(s); print("CAMBIOS: " + ("; ".join(hechos) if hechos else "ninguno"))
