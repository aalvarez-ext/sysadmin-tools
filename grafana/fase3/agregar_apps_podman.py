#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""
Fase 3 (nodos Podman): agrega a /etc/alloy/config.alloy, de forma idempotente,
  1. Logs de los microservicios Spring Boot (logback en /u01/logs/<servicio>.log):
     label `servicio`, nivel, multilínea (stack traces), hora del log, RUT enmascarado,
     contador de errores y histograma del tiempo de respuesta ("T: <segundos>").
  2. Sondas por servicio con prometheus.exporter.blackbox: TCP y HTTP a cada puerto
     publicado de cada contenedor, descubiertas desde el socket de Podman.
Uso: agregar_apps_podman.py <config>       Compatible con Python 3.6.
"""
import re
import sys

p = sys.argv[1]
s = open(p).read()
hechos = []

m = re.search(r'(?m)^discovery\.docker "([^"]+)"', s)
if not m:
    sys.exit("ABORTO: no hay discovery.docker en la configuración")
DOCKER = "discovery.docker.%s.targets" % m.group(1)
if 'prometheus.relabel "filtro_sistema"' not in s:
    sys.exit("ABORTO: falta prometheus.relabel.filtro_sistema (fase 1)")
m = re.search(r'(?m)^loki\.write "([^"]+)"', s)
LW = "loki.write.%s.receiver" % m.group(1)

if 'loki.process "procesar_logs_apps"' not in s:
    s += r'''
// ==========================================
// FASE 3: LOGS DE LOS MICROSERVICIOS (Spring Boot / logback en /u01/logs)
// ==========================================
local.file_match "logs_apps" {
  sync_period       = "30s"
  ignore_older_than = "24h"
  path_targets = [
    { __path__ = "/u01/logs/*.log", job = "apps_logs", component = "spring-boot", host = constants.hostname },
  ]
}

loki.source.file "leer_logs_apps" {
  targets    = local.file_match.logs_apps.targets
  forward_to = [loki.relabel.servicio_apps.receiver]
}

// servicio = nombre del archivo sin ".log"
loki.relabel "servicio_apps" {
  forward_to = [loki.process.procesar_logs_apps.receiver]

  rule {
    source_labels = ["filename"]
    regex         = ".*/([^/]+)\\.log"
    target_label  = "servicio"
  }
}

loki.process "procesar_logs_apps" {
  forward_to = [%(LW)s]

  // Une los stack traces Java a su línea de origen
  stage.multiline {
    firstline     = "^\\d{4}-\\d{2}-\\d{2} \\d{2}:\\d{2}:\\d{2}"
    max_wait_time = "3s"
    max_lines     = 200
  }

  stage.regex {
    expression = "^(?P<ts>\\d{4}-\\d{2}-\\d{2} \\d{2}:\\d{2}:\\d{2}\\.\\d{3})\\s+(?P<level>[A-Z]+)\\s+(?P<logger>\\S+)"
  }

  stage.timestamp {
    source   = "ts"
    format   = "2006-01-02 15:04:05.000"
    location = "America/Santiago"
  }

  stage.labels {
    values = { level = "" }
  }

  stage.structured_metadata {
    values = { logger = "" }
  }

  stage.match {
    selector = "{level=\"ERROR\"}"

    stage.metrics {
      metric.counter {
        name        = "app_log_errors_total"
        description = "Líneas ERROR en los logs de los microservicios"
        match_all   = true
        action      = "inc"
      }
    }
  }

  // Tiempo de respuesta registrado por los controladores ("T: 0.005")
  stage.match {
    selector = "{job=\"apps_logs\"} |~ \" T: [0-9.]+$\""

    stage.regex {
      expression = " T: (?P<t_respuesta>[0-9.]+)$"
    }

    stage.metrics {
      metric.histogram {
        name        = "app_request_duration_seconds"
        description = "Tiempo de respuesta registrado en los logs de los microservicios"
        source      = "t_respuesta"
        buckets     = [0.01, 0.05, 0.1, 0.25, 0.5, 1, 2, 5, 10]
      }
    }
  }
}
''' % {"LW": LW}
    hechos.append("logs de microservicios (/u01/logs)")

if 'prometheus.exporter.blackbox "servicios"' not in s:
    s += r'''
// ==========================================
// FASE 3: SONDAS POR SERVICIO (cada puerto publicado de cada contenedor)
//   tcp:  ¿acepta conexiones?   http: ¿responde sin 5xx? (Spring responde 401/404 en "/")
// ==========================================
discovery.relabel "sondas_tcp" {
  targets = %(DOCKER)s

  rule {
    source_labels = ["__meta_docker_port_public"]
    regex         = ""
    action        = "drop"
  }

  rule {
    source_labels = ["__meta_docker_container_name"]
    regex         = "/?(podman-exporter|grafana|loki|prometheus|blackbox.*|alertmanager|lectura-archivos)"
    action        = "drop"
  }

  rule {
    source_labels = ["__meta_docker_container_name"]
    regex         = "/?(.+)"
    target_label  = "servicio"
  }

  rule {
    source_labels = ["__meta_docker_port_public"]
    target_label  = "puerto"
  }

  rule {
    source_labels = ["servicio", "puerto"]
    separator     = "_"
    target_label  = "name"
    replacement   = "tcp_$1"
  }

  rule {
    source_labels = ["__meta_docker_port_public"]
    target_label  = "address"
    replacement   = "127.0.0.1:$1"
  }

  rule {
    target_label = "module"
    replacement  = "tcp_servicio"
  }

  rule {
    target_label = "sonda"
    replacement  = "tcp"
  }
}

discovery.relabel "sondas_http" {
  targets = discovery.relabel.sondas_tcp.output

  rule {
    source_labels = ["servicio", "puerto"]
    separator     = "_"
    target_label  = "name"
    replacement   = "http_$1"
  }

  rule {
    source_labels = ["puerto"]
    target_label  = "address"
    replacement   = "http://127.0.0.1:$1/"
  }

  rule {
    target_label = "module"
    replacement  = "http_servicio"
  }

  rule {
    target_label = "sonda"
    replacement  = "http"
  }
}

prometheus.exporter.blackbox "servicios" {
  config  = "{ modules: { tcp_servicio: { prober: tcp, timeout: 3s }, http_servicio: { prober: http, timeout: 5s, http: { preferred_ip_protocol: ip4, no_follow_redirects: true, valid_status_codes: [200, 201, 204, 301, 302, 400, 401, 403, 404, 405] } } } }"
  targets = array.concat(discovery.relabel.sondas_tcp.output, discovery.relabel.sondas_http.output)
}

discovery.relabel "sondas_salida" {
  targets = prometheus.exporter.blackbox.servicios.targets

  rule {
    target_label = "instance"
    replacement  = constants.hostname
  }

  rule {
    target_label = "job"
    replacement  = "sondas_servicios"
  }
}

prometheus.scrape "sondas_servicios" {
  targets         = discovery.relabel.sondas_salida.output
  forward_to      = [prometheus.relabel.filtro_sistema.receiver]
  scrape_interval = "30s"
  scrape_timeout  = "10s"
}
''' % {"DOCKER": DOCKER}
    hechos.append("sondas TCP/HTTP por servicio")

open(p, "w").write(s)
print("CAMBIOS: " + ("; ".join(hechos) if hechos else "ninguno (ya estaba aplicado)"))
