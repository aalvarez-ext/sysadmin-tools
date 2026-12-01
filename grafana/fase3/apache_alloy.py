#!/usr/bin/env python3
# Agrega a Alloy (Apache) la lectura de monitoreo_tiempos_log -> histograma de latencia. No envía las líneas a Loki.
import re, sys
p = sys.argv[1]; s = open(p).read()
if 'loki.process "tiempos_apache"' in s: print("CAMBIOS: ninguno"); sys.exit(0)
lw = re.search(r'(?m)^loki\.write "([^"]+)"', s).group(1)
s += r'''
// ==========================================
// FASE 3: TIEMPO DE RESPUESTA DE APACHE (log aparte monitoreo_tiempos_log, %%D en microsegundos)
//   Solo genera métricas; las líneas no se envían a Loki.
// ==========================================
local.file_match "tiempos_apache" {
  path_targets = [
    { __path__ = "/var/log/httpd/monitoreo_tiempos_log", job = "apache_tiempos", host = constants.hostname },
  ]
}

loki.source.file "leer_tiempos_apache" {
  targets    = local.file_match.tiempos_apache.targets
  forward_to = [loki.process.tiempos_apache.receiver]
}

loki.process "tiempos_apache" {
  forward_to = [loki.write.%s.receiver]

  stage.regex {
    expression = "^(?P<ts>\\S+) (?P<vhost>\\S+) (?P<status>\\d{3}) (?P<us>\\d+) \"(?P<backend>[^\"]*)\" (?P<method>\\S+)$"
  }

  stage.template {
    source   = "codigo"
    template = "{{ printf \"%%.1sxx\" .status }}"
  }

  stage.labels {
    values = { vhost = "", backend = "", codigo = "" }
  }

  stage.metrics {
    metric.histogram {
      name        = "apache_request_duration_microseconds"
      description = "Tiempo de respuesta de Apache (%%D) por virtual host, backend y clase de código"
      source      = "us"
      buckets     = [5000, 25000, 100000, 250000, 500000, 1000000, 2500000, 5000000, 10000000, 30000000]
    }
  }

  stage.drop {
    expression          = ".*"
    drop_counter_reason = "solo_metricas"
  }
}
''' % lw
open(p, "w").write(s); print("CAMBIOS: tiempos de Apache")
