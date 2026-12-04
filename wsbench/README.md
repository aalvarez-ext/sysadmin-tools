# wsbench

Mide el tiempo de respuesta de un servicio HTTP/REST/SOAP. Viene configurado para **wsinfocomsybase**
(Spring Boot en podman, puerto `10011` en ptest1/ptest2), pero sirve para cualquier endpoint.

## Cómo ejecutarlo

```bash
cd ~/sysadmin-tools/wsbench
make install        # compila y deja el binario en ~/.local/bin/wsbench
wsbench             # abre la interfaz web en el navegador
```

Sin instalar: `go run .` (o `make build && ./wsbench`). Opciones del modo web:

```bash
wsbench web -p 8091          # puerto (si está ocupado, usa uno libre)
wsbench web -no-open         # no abrir el navegador; copia la URL que imprime
wsbench web -listen 0.0.0.0  # accesible desde otras máquinas (protegido por token)
```

La URL incluye un token (`?t=…`): sin él la API no responde. Ctrl+C detiene el servidor.
Al iniciar una corrida la URL agrega `&job=<id>`: si recargas la página o la abres en otra pestaña,
sigue la corrida en vivo.

## La interfaz web

**Panel izquierdo:** destinos (se miden en paralelo, en las mismas condiciones), credenciales, RUTs,
modo y validación. La configuración se recuerda en el navegador, **salvo la clave**, que solo vive en
memoria durante la corrida y no llega al disco ni al historial.

- **Ráfaga:** N peticiones por destino, con concurrencia, calentamiento (no cuenta; la JVM y el pool de
  BD tardan en entrar en calor) y pausa opcional.
- **Monitoreo:** una consulta cada X segundos durante Y minutos (o sin límite). Sirve para cazar picos
  esporádicos, como los de 18–25 s cuando Sybase cierra conexiones del pool.
- **RUTs:** se rotan en `{{rut}}`. Conviene mezclar RUTs con y sin registros.
- **Códigos OK:** wsinfocomsybase responde HTTP 200 también en error; un `codigoRetorno` fuera de la
  lista (por defecto `0,1`) cuenta como fallo. 3 = credenciales/usuario no vigente/parámetros.

**En vivo:** tarjeta por destino (p50, p95, máx, errores, lentas, tiempo de servidor vs. red), línea de
tiempo por petición con umbral y errores (escala lineal o logarítmica), estadística completa,
histograma, desglose por fase (DNS/TCP/TLS/servidor/descarga) y tabla de las últimas peticiones
(filtrable a lentas y errores). Botones para ver la primera respuesta y descargar el CSV.

**Log del servicio:** por SSH lee el log de cada destino (`podman exec <contenedor> tail -n N <log>`) y
muestra:

- estado, imagen, CPU y memoria del contenedor;
- tiempo interno que registra el propio servicio (`T:`): p50/p95/p99/máx y gráfico por minuto;
- **tu corrida vs. el servicio**: cuánto del tiempo total es interno (BD) y cuánto red + HTTP + Spring;
- consultas más lentas, errores agrupados, consultas por usuario;
- avisos del pool de conexiones (HikariPool), que suelen preceder los picos;
- **desfase de reloj** del servidor (ptest1/ptest2 iban ~24 s atrasados y sin NTP al 2026-12-04); la
  comparación con la corrida lo compensa.

Cada destino necesita host SSH (`ptest1-user`), contenedor y ruta del log (ya vienen en el preset).

**Historial:** cada corrida se guarda en `~/.local/share/wsbench/historial/` (sin la clave ni las
respuestas). Se puede reabrir, descargar en CSV o borrar.

## wsinfocomsybase

| | |
|---|---|
| Contenedor | `ws-infocom-sybase` (imagen `ccsbic/wsinfocomsybase`), usuario `usuariopdm` |
| Endpoint | `POST /rest/consulta`, cuerpo `{"rutAfectado":"..."}` |
| Credenciales | cabeceras `codUsuario` y `pasUsuario` |
| Respuesta | siempre HTTP 200; `codigoRetorno` 0 = con morosidad, 1 = no moroso, 3 = error |
| Log | `/u01/logs/ws-infocom-sybase.log` (dentro del contenedor), `T:` en segundos |
| BD | Sybase `desasybase:5050`, pool Hikari de hasta 10 conexiones |

## Modo terminal

```bash
read -rs WS_PASS; export WS_PASS      # la clave no queda en el historial de bash
wsbench -n 50 -ok 0,1 -ruts 11111111-1 -d '{"rutAfectado":"{{rut}}"}' \
  -H 'codUsuario: USUARIO' -H 'pasUsuario: ${WS_PASS}' -csv medicion.csv \
  -u http://192.168.221.61:10011/rest/consulta \
  -u http://192.168.221.62:10011/rest/consulta

# monitoreo: una consulta cada 30 s durante 2 h, marcar lentas sobre 500 ms
wsbench -n 0 -i 30s -dur 2h -lenta 500 ...
```

`wsbench -h` muestra todas las opciones. Los valores de `-H` expanden `${VAR}` (usar comillas simples).

## Tiempos

total = DNS + TCP + TLS + **servidor** + descarga. *Servidor* es desde que se terminó de enviar la
petición hasta el primer byte de la respuesta: Spring Boot + la consulta a la base de datos.
