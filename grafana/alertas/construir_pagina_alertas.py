#!/usr/bin/env python3
"""Construye la página "Alertas" de Docmost a partir de alertas/provisioning e inhibiciones.json.
Uso: construir_pagina_alertas.py <salida.md> "<texto de verificación>" """
import glob, json, os, sys, yaml

BASE = os.path.dirname(os.path.abspath(__file__)); P = os.path.join(BASE, "provisioning"); F = "```"
salida, verif = sys.argv[1], sys.argv[2]
ORDEN = ["reglas-servidores", "reglas-aplicaciones", "reglas-linea-base", "reglas-batch", "reglas-sap-ase", "reglas-urls", "reglas-apache", "reglas-grabaciones"]
archivos = [f for f in ORDEN if os.path.exists(os.path.join(P, f + ".yaml"))]
archivos += sorted(os.path.basename(f)[:-5] for f in glob.glob(os.path.join(P, "reglas-*.yaml")) if os.path.basename(f)[:-5] not in archivos)
grupos = [(f, yaml.safe_load(open(os.path.join(P, f + ".yaml")))["groups"][0]) for f in archivos]
total = sum(len(g["rules"]) for _, g in grupos)
resumen = "; ".join("`%s` (%d, %s)" % (g["name"], len(g["rules"]), g["folder"]) for _, g in grupos)

filas = []
for f, g in grupos:
    for r in g["rules"]:
        e = [d["model"]["expr"] for d in r["data"] if d["model"].get("expr")][0]
        if r.get("record"):
            cond = ("%s = %s" % (r["record"]["metric"], e)).replace("|", "\\|")
            filas.append("| `%s` | %s | grabación | — | `%s%s` |" % (g["name"], r["title"], cond[:150], "…" if len(cond) > 150 else ""))
            continue
        ev = [d["model"]["conditions"][0]["evaluator"] for d in r["data"] if d["model"].get("type") == "threshold"][0]
        cond = ("%s %s %s" % (e, "<" if ev["type"] == "lt" else ">", ev["params"][0])).replace("|", "\\|")
        filas.append("| `%s` | %s | %s | %s | `%s%s` |" % (g["name"], r["title"], r["labels"]["severity"], r.get("for", "0s"), cond[:150], "…" if len(cond) > 150 else ""))

def mt(ms): return ", ".join("%s%s%s" % (m["label"], m["type"], m["value"]) for m in ms).replace("|", "\\|")
inh = json.load(open(os.path.join(BASE, "inhibiciones.json")))
inh_rows = ["| `%s` | `%s` | `%s` | %s | %s |" % (i["name"], mt(i["source_matchers"]), mt(i["target_matchers"]), ", ".join(i["equal"]), i["nota"]) for i in inh]

md = """# Alertas

> **%s** %d reglas Grafana-managed en %d grupos: %s. Notificaciones por el Alertmanager interno de Grafana hacia Google Chat, ruteadas por `entorno`.

## Cómo se administran

| Qué | Dónde | Cómo se cambia |
| --- | --- | --- |
| Reglas | `grafana/provisioning/alerting/reglas-*.yaml` en el servidor central (un archivo por grupo) | Se generan con `alertas/generar_reglas.py` (proyecto de monitoreo), se prueban en seco con `alertas/probar_reglas.py` y se despliegan con `alertas/desplegar_alertas.py` (como `usuariopdm`) |
| Rutas y horarios | `policies.yaml` (incluye `muteTimes`) | Igual que las reglas |
| Plantilla de Google Chat | `templates.yaml` (`gchat_templates`) | Igual que las reglas. Ver página Integraciones |
| Contact point | `contact-points.yaml` | Solo en el servidor (contiene el webhook) |
| Inhibiciones | API `notifications.alerting.grafana.app/v1beta1` `inhibitionrules` (no hay archivo ni UI) | `alertas/inhibiciones.json` y la API |

`desplegar_alertas.py` respalda todo el directorio en `grafana/respaldo-alerting-fase2-<fecha>.tgz`, copia los archivos, reinicia Grafana y, si no queda sano en 150 s o hay errores de provisioning, restaura el respaldo. Esta página se genera con `alertas/construir_pagina_alertas.py`.

:::warning
Al editar a mano: en los horarios la semana empieza el **domingo**. Un rango `monday:sunday` es inválido y Grafana **no arranca** (`start day cannot be before end day`); para "todos los días" usar `sunday:saturday`. Las reglas con `provenance: file` no se pueden cambiar por API ni en la interfaz.
:::

## Rutas por entorno

| `entorno` | Notifica | Repetición |
| --- | --- | --- |
| `produccion` | Inmediato, a cualquier hora | cada 1 h |
| `testing` | Solo en `horario_habil`: lunes a viernes 08:30–18:30 (America/Santiago) | cada 12 h |
| `desarrollo` | **No notifica** (`mute_time_intervals: [siempre]`); las alertas se ven en Grafana | — |
| sin `entorno` | Ruta raíz: inmediato | cada 4 h |

Agrupación: `alertname`, `entorno`, `instance`. Todas las reglas conservan `entorno` y `tipo`.

## Inhibiciones

| Nombre | Origen | Destino | Iguales | Para qué |
| --- | --- | --- | --- | --- |
%s

## Reglas

| Grupo | Regla | Severidad | `for` | Condición |
| --- | --- | --- | --- | --- |
%s

Cada regla tiene las anotaciones `runbook_url` (página de Docmost; en las batch, la del proceso según `proceso`) y `dashboard_url` (dashboard de Grafana ya filtrado), que aparecen como enlaces en Google Chat junto a **Ver en Grafana** y **Silenciar**.

## Línea base, reglas de grabación y SLO

- **Reglas de grabación** (`bic_grabaciones`): Grafana las evalúa cada minuto y escribe el resultado en Prometheus (`bic:fallas:count`, `bic:url_error_ratio:rate{5m,30m,1h,6h}`, `bic:servicio_error_ratio:rate{5m,30m,1h,6h}`, `bic:apache_requests:rate10m`, `bic:app_errors:rate10m`). Para que Grafana pueda escribir, la fuente Prometheus tiene `prometheusType: Prometheus` (sin eso usaba la ruta de Mimir y recibía 404).
- **Desviación de la línea base** (`linea_base`): tráfico de Apache bajo 30 %% o sobre 300 %% de lo normal para esa hora (promedio de hace 1 y 7 días); errores de una aplicación sobre 5 × los de ayer a la misma hora. Empiezan a evaluar cuando existe historia con las etiquetas nuevas (desde el 25-11-2026).
- **SLO: solo indicador, sin alertas.** Los objetivos (portales 99,5 %% en 30 días, servicios 99 %% en 7 días) se ven en la fila **SLO (indicador)** de los dashboards *BIC · Portales Web* y *BIC · Servicios y Aplicaciones*: disponibilidad, presupuesto de error restante y velocidad de quema. Las fallas reales ya avisan con `UrlCaida`, `ServicioNoResponde` y `ServicioHttpConError`.

## Historial de cambios

- **Fase 2 (24-11-2026):** `entorno`/`tipo` en todas las reglas, contenedores robustos ante series duplicadas, disco en tres niveles (90 %%, 95 %%, se llena en 24 h), grupo `servidores_apache`, rutas por entorno, horarios, plantilla nueva e inhibiciones.
- **Fase 5 (24-11-2026):** reglas de grabación, alertas SLO con quema de presupuesto, alertas de línea base y 3 inhibiciones nuevas.
- **SLO como indicador (24-11-2026):** se retiran las 4 alertas SLO (`SloPortalQuemaRapida/Lenta`, `SloServicioQuemaRapida/Lenta`, declaradas en `deleteRules`) y sus 3 inhibiciones; el grupo pasa a llamarse `linea_base` (`reglas-linea-base.yaml`). El SLO queda como paneles en los dashboards.
- **Fase 3 (24-11-2026):** grupo `servicios_aplicaciones`: `ServicioNoResponde` (TCP), `ServicioHttpConError` (conecta pero no responde HTTP), `ServicioErroresEnLog`, `ServicioLento` (Beyla), `ApacheLento` (`%%D`) y `SapAseRespuestaLenta` (consulta testigo).

## Archivos desplegados

**`policies.yaml`**

%s
%s
%s
""" % (verif, total, len(grupos), resumen, "\n".join(inh_rows), "\n".join(filas), F + "yaml", open(os.path.join(P, "policies.yaml")).read().rstrip(), F)
for f, _ in grupos:
    md += "\n**`%s.yaml`**\n\n%syaml\n%s\n%s\n" % (f, F, open(os.path.join(P, f + ".yaml")).read().rstrip(), F)
open(salida, "w").write(md)
print("página:", len(md), "caracteres,", total, "reglas")
