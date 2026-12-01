#!/usr/bin/env python3
# Agrega el label "sonda" (tcp/http) a las sondas por servicio, para que TCP y HTTP no colisionen. Idempotente.
import sys
p = sys.argv[1]; s = open(p).read(); n = 0
for tipo in ("tcp", "http"):
    old = '''  rule {
    target_label = "module"
    replacement  = "%s_servicio"
  }
}''' % tipo
    new = old[:-2] + '''
  rule {
    target_label = "sonda"
    replacement  = "%s"
  }
}''' % tipo
    if ('replacement  = "%s"\n  }\n}' % tipo) in s and 'target_label = "sonda"' in s.split('discovery.relabel "sondas_%s"' % tipo)[1].split("\n}\n")[0]:
        continue
    if s.count(old) == 1:
        s = s.replace(old, new); n += 1
open(p, "w").write(s); print("CAMBIOS: label sonda en %d bloques" % n)
