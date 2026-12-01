"""Reordena Servicios y Aplicaciones y Portales Web por importancia: primero lo que falla ahora,
luego errores/tendencias y al final el SLO (indicador) y los logs completos. Idempotente.
Cada fila: (título de fila o None, [[(título panel, ancho, alto), ...] por línea])."""
import sys
sys.path.insert(0, "dashboards"); from gapi import api

ORDEN = {
    "bic-servicios": [
        ("Estado de los servicios", [
            [("TCP caídos", 4, 4), ("HTTP caídos", 4, 4), ("Errores 1 h", 4, 4), ("SAP ASE consulta testigo", 8, 4), ("Sondas", 4, 4)],
            [("Sondas con falla", 24, 6)],
            [("Disponibilidad por servicio (TCP)", 12, 18), ("Respuesta HTTP por servicio", 12, 18)]]),
        ("Errores", [
            [("Errores en logs por servicio (24 h)", 12, 9), ("Errores de los microservicios", 12, 9)]]),
        ("Tiempos de respuesta", [
            [("Latencia de la sonda HTTP (top 10)", 12, 8), ("Tiempo registrado en logs (T:) p95", 12, 8)],
            [("Beyla: p95 por servicio (piloto testpodmandos)", 12, 8), ("Beyla: peticiones y 5xx por servicio", 12, 8)],
            [("Apache: p95 por virtual host", 12, 8), ("Apache: p95 por backend", 12, 8)]]),
        ("SLO (indicador)", [
            [("Disponibilidad 7d vs objetivo 99 %", 14, 9), ("Global 7d", 4, 9), ("Velocidad de quema del presupuesto (1 h)", 6, 9)]]),
        ("Logs de los microservicios", [
            [("Logs de los microservicios", 24, 12)]]),
    ],
    "boletin-urls-blackbox-v1": [
        ("Resumen Ejecutivo de Portales Web", [
            [("Aplicaciones Caídas (DOWN)", 5, 4), ("Aplicaciones Online (UP)", 5, 4), ("Menor Vigencia SSL", 5, 4),
             ("Tiempo de Respuesta Promedio", 5, 4), ("URLs Monitoreadas", 4, 4)]]),
        ("Estado en Tiempo Real por Aplicación Web", [
            [("Inventario de Aplicaciones Angular, Estado HTTP, Latencia y SSL", 24, 11)]]),
        ("Disponibilidad Histórica y Certificados SSL", [
            [("Línea de Tiempo de Disponibilidad", 14, 10), ("Días Restantes de Certificados SSL", 10, 10)]]),
        ("Rendimiento y Desglose de Latencia HTTP", [
            [("Tiempo Total de Respuesta por URL", 14, 8), ("Desglose Promedio por Fase (DNS / TCP / TLS / Servidor)", 10, 8)]]),
        ("SLO (indicador)", [
            [("Disponibilidad 30d vs objetivo 99,5 %", 14, 9), ("Global 30d", 4, 9), ("Velocidad de quema del presupuesto (1 h)", 6, 9)]]),
    ],
}

for uid, filas in ORDEN.items():
    f = api("GET", "/api/dashboards/uid/" + uid)["data"]; d = f["dashboard"]
    planos = []
    for p in d["panels"]:  # aplanar filas colapsadas
        planos.append(p); planos += p.pop("panels", []) if p.get("type") == "row" else []
    filas_exist = {p["title"]: p for p in planos if p["type"] == "row"}
    resto = {p.get("title"): p for p in planos if p["type"] != "row"}
    nuevos, y, maxid = [], 0, max(p.get("id", 0) for p in planos)
    for titulo, lineas in filas:
        r = filas_exist.pop(titulo, None)
        if r is None: maxid += 1; r = {"type": "row", "title": titulo, "id": maxid}
        r.update({"collapsed": False, "panels": [], "gridPos": {"h": 1, "w": 24, "x": 0, "y": y}}); nuevos.append(r); y += 1
        for linea in lineas:
            x = 0; alto = 0
            for t, w, h in linea:
                p = resto.pop(t); p["gridPos"] = {"h": h, "w": w, "x": x, "y": y}; nuevos.append(p); x += w; alto = max(alto, h)
            y += alto
    if filas_exist: print("  filas vacías quitadas:", list(filas_exist))  # sus paneles ya se reubicaron
    if resto:  # nada se pierde: los paneles no listados quedan al final
        print("  sin ubicar:", list(resto))
        for p in resto.values():
            p["gridPos"]["y"] = y; y += p["gridPos"]["h"]; nuevos.append(p)
    d["panels"] = nuevos
    r = api("POST", "/api/dashboards/db", {"dashboard": d, "folderUid": f["meta"]["folderUid"], "overwrite": False, "message": "Orden por importancia; SLO al final"})
    print("%-26s %s v%s  %d paneles" % (uid, r["status"], r["data"].get("version"), len(nuevos)))
