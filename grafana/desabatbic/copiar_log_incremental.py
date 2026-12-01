#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""
Copia SOLO las líneas nuevas de un log que su dueño recorta reemplazando el archivo
(p. ej. supcam.sh: `tail -n 5000 execproc.log > execproc.tmp; mv execproc.tmp execproc.log`).

- Solo lee el log de origen; nunca lo modifica.
- Recuerda las últimas líneas copiadas (firma) en ~/monitoreo/estado/<nombre>.json
  y en cada ejecución agrega lo que vino después a ~/monitoreo/logs/<nombre>.log,
  que solo crece (Alloy lo lee sin duplicados). Rota a <nombre>.log.1 al pasar 20 MB.
- La primera vez no copia lo antiguo: solo marca el punto de partida.
- Imprime métricas en formato Prometheus para el recolector.

Uso: copiar_log_incremental.py <nombre> <log_origen> <proceso>
Compatible con Python 3.6.
"""
import json
import os
import sys

# infocomdesa tiene el home en 700 y otros usuarios umask 027: la copia debe quedar legible para Alloy.
os.umask(0o022)

FIRMA = 3
MAX_BYTES = 20 * 1024 * 1024
MARCA_TAREA = "Actualizando tarea"


def main():
    nombre, origen, proceso = sys.argv[1], sys.argv[2], sys.argv[3]
    base = os.path.dirname(os.path.abspath(__file__))
    dir_estado = os.path.join(base, "estado")
    dir_logs = os.path.join(base, "logs")
    for d in (dir_estado, dir_logs):
        if not os.path.isdir(d):
            os.makedirs(d, 0o755)
    f_estado = os.path.join(dir_estado, nombre + ".json")
    f_destino = os.path.join(dir_logs, nombre + ".log")
    usuario = os.environ.get("USER") or os.environ.get("LOGNAME") or ""
    labels = 'usuario="%s",proceso="%s",log="%s"' % (usuario, proceso, nombre)

    try:
        with open(origen, "rb") as fh:
            lineas = fh.read().decode("latin-1").splitlines()
        ok = 1
    except (IOError, OSError):
        lineas, ok = [], 0

    estado = {"firma": None, "tareas": 0}
    if os.path.exists(f_estado):
        try:
            with open(f_estado) as fh:
                estado.update(json.load(fh))
        except ValueError:
            pass

    nuevas = []
    if ok:
        firma = estado.get("firma")
        if firma is None:
            pass  # primera ejecución: no se copia lo antiguo
        elif not firma:
            nuevas = lineas
        else:
            # Busca la firma completa; si el recorte se comió parte de ella, prueba
            # con sus últimas líneas (la cola del archivo sobrevive al recorte).
            pos = None
            for k in range(len(firma), 0, -1):
                sub = firma[-k:]
                for i in range(len(lineas) - k, -1, -1):
                    if lineas[i:i + k] == sub:
                        pos = i + k
                        break
                if pos is not None:
                    break
            nuevas = lineas[pos:] if pos is not None else lineas

        if nuevas:
            if os.path.exists(f_destino) and os.path.getsize(f_destino) > MAX_BYTES:
                os.rename(f_destino, f_destino + ".1")
            with open(f_destino, "ab") as fh:
                fh.write(("\n".join(nuevas) + "\n").encode("utf-8"))
            estado["tareas"] = int(estado.get("tareas", 0)) + sum(1 for l in nuevas if MARCA_TAREA in l)
        estado["firma"] = lineas[-FIRMA:]
        tmp = f_estado + ".tmp"
        with open(tmp, "w") as fh:
            json.dump(estado, fh)
        os.rename(tmp, f_estado)

    print('batch_log_source_readable{%s} %d' % (labels, ok))
    print('batch_log_lines_copied{%s} %d' % (labels, len(nuevas)))
    print('batch_tasks_completed_total{%s} %d' % (labels, int(estado.get("tareas", 0))))


if __name__ == "__main__":
    main()
