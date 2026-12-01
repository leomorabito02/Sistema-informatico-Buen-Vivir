"""Contentful falso para el stack e2e.

Imita las partes de Contentful que usa Educación: la Content Delivery API
(lectura de lo publicado, con "includes"), la Content Management API
(borradores, versiones, publicar y despublicar) y la Upload API (adjuntos).
Guarda todo en memoria: cada arranque empieza con las áreas formativas de
SEMILLA y nada más. No hace pedidos a ningún lado.

Uso: python servidor.py --puerto 8080 --url-publica http://localhost:18095
"""

import argparse
import json
import re
import secrets
import string
import threading
from datetime import datetime, timezone
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from urllib.parse import parse_qs, urlparse

LOCALE = "en-US"
MAX_UPLOAD = 20 * 1024 * 1024

SEMILLA_AREAS = [
    ("area-oficios", "Oficios", "Formación en oficios"),
    ("area-informatica", "Informática", "Herramientas digitales"),
    ("area-huerta", "Huerta y ambiente", "Huerta, compostaje y cuidado del ambiente"),
]

lock = threading.Lock()
entries = {}  # id -> registro (ver nuevo_registro)
assets = {}
uploads = {}  # id -> bytes
URL_PUBLICA = ""


def ahora():
    return datetime.now(timezone.utc).strftime("%Y-%m-%dT%H:%M:%S.%f")[:-3] + "Z"


def nuevo_id():
    return "".join(secrets.choice(string.ascii_letters + string.digits) for _ in range(22))


def nuevo_registro(tipo, content_type, fields, rid=None):
    t = ahora()
    return {
        "id": rid or nuevo_id(),
        "type": tipo,
        "contentType": content_type,
        "fields": fields,
        "version": 1,
        "publishedVersion": 0,
        "published": None,  # copia de fields al publicar
        "createdAt": t,
        "updatedAt": t,
    }


def sys_de(r, publicado=False):
    s = {
        "id": r["id"],
        "type": r["type"],
        "createdAt": r["createdAt"],
        "updatedAt": r["updatedAt"],
    }
    if not publicado:
        s["version"] = r["version"]
        if r["publishedVersion"]:
            s["publishedVersion"] = r["publishedVersion"]
    if r["contentType"]:
        s["contentType"] = {"sys": {"type": "Link", "linkType": "ContentType", "id": r["contentType"]}}
    return s


def sin_locale(fields):
    """Pasa {"campo": {"en-US": v}} a {"campo": v}, como responde la CDA."""
    out = {}
    for k, v in (fields or {}).items():
        if isinstance(v, dict) and LOCALE in v:
            out[k] = v[LOCALE]
        elif isinstance(v, dict) and len(v) == 1:
            out[k] = next(iter(v.values()))
        else:
            out[k] = v
    return out


def vista_cma(r):
    return {"sys": sys_de(r), "fields": r["fields"]}


def vista_cda(r):
    return {"sys": sys_de(r, publicado=True), "fields": sin_locale(r["published"])}


def links_de(valor):
    """Devuelve los (linkType, id) que haya dentro de un valor de campo."""
    if isinstance(valor, list):
        for v in valor:
            yield from links_de(v)
    elif isinstance(valor, dict):
        s = valor.get("sys")
        if isinstance(s, dict) and s.get("type") == "Link" and s.get("linkType") in ("Entry", "Asset"):
            yield s["linkType"], s.get("id", "")


def includes_de(items, profundidad):
    inc_e, inc_a, vistos = {}, {}, set()
    frontera = list(items)
    for _ in range(max(0, profundidad)):
        siguiente = []
        for r in frontera:
            for valor in sin_locale(r["published"]).values():
                for tipo, lid in links_de(valor):
                    if (tipo, lid) in vistos:
                        continue
                    vistos.add((tipo, lid))
                    destino = (entries if tipo == "Entry" else assets).get(lid)
                    if not destino or not destino["published"]:
                        continue
                    if tipo == "Entry":
                        inc_e[lid] = vista_cda(destino)
                        siguiente.append(destino)
                    else:
                        inc_a[lid] = vista_cda(destino)
        frontera = siguiente
    return {"Entry": list(inc_e.values()), "Asset": list(inc_a.values())}


def valor_plano(fields, campo):
    v = sin_locale(fields).get(campo)
    if isinstance(v, dict) and isinstance(v.get("sys"), dict):
        return v["sys"].get("id")
    return v


def cumple_filtros(r, fields, q):
    for clave, valores in q.items():
        valor = valores[0]
        if clave in ("content_type", "include", "order", "access_token", "limit", "skip"):
            continue
        if clave == "sys.id":
            if r["id"] != valor:
                return False
        elif clave == "sys.publishedVersion[exists]":
            publicado = bool(r["publishedVersion"])
            if publicado != (valor == "true"):
                return False
        elif clave.startswith("fields.") and clave.endswith("[in]"):
            campo = clave[len("fields."):-len("[in]")]
            if str(valor_plano(fields, campo)) not in valor.split(","):
                return False
        elif clave.startswith("fields."):
            if str(valor_plano(fields, clave[len("fields."):])) != valor:
                return False
    return True


def coleccion(items):
    return {"sys": {"type": "Array"}, "total": len(items), "skip": 0, "limit": 1000, "items": items}


def error(handler, status, error_id, mensaje):
    handler.responder(status, {"sys": {"type": "Error", "id": error_id}, "message": mensaje})


class Handler(BaseHTTPRequestHandler):
    server_version = "contentful-falso"

    def log_message(self, fmt, *args):
        print("%s %s" % (self.command, self.path.split("?")[0]), flush=True)

    def responder(self, status, cuerpo=None, crudo=None, tipo="application/json"):
        datos = crudo if crudo is not None else (json.dumps(cuerpo).encode() if cuerpo is not None else b"")
        self.send_response(status)
        if datos:
            self.send_header("Content-Type", tipo)
        self.send_header("Content-Length", str(len(datos)))
        self.end_headers()
        if datos:
            self.wfile.write(datos)

    def cuerpo(self):
        largo = int(self.headers.get("Content-Length") or 0)
        if largo > MAX_UPLOAD:
            return None
        return self.rfile.read(largo) if largo else b""

    def version_ok(self, r):
        pedida = self.headers.get("X-Contentful-Version")
        if pedida is not None and int(pedida) != r["version"]:
            error(self, 409, "VersionMismatch", "versión %s, actual %d" % (pedida, r["version"]))
            return False
        return True

    def ruta(self):
        u = urlparse(self.path)
        return u.path.rstrip("/"), parse_qs(u.query)

    # -- GET --
    def do_GET(self):
        path, q = self.ruta()
        if path == "/salud":
            return self.responder(200, {"estado": "ok"})
        m = re.fullmatch(r"/files/([^/]+)/[^/]+", path)
        if m:
            with lock:
                datos = uploads.get(m.group(1))
            if datos is None:
                return error(self, 404, "NotFound", "archivo inexistente")
            return self.responder(200, crudo=datos, tipo="application/octet-stream")

        m = re.fullmatch(r"/spaces/[^/]+/environments/[^/]+(/.*)", path)
        if not m:
            return error(self, 404, "NotFound", "ruta desconocida")
        sub = m.group(1)
        es_cda = "access_token" in q
        with lock:
            if sub == "/entries":
                ct = q.get("content_type", [None])[0]
                if es_cda:
                    elegidas = [r for r in entries.values() if r["published"]
                                and (not ct or r["contentType"] == ct)
                                and cumple_filtros(r, r["published"], q)]
                    elegidas.sort(key=lambda r: r["createdAt"], reverse=True)
                    prof = int(q.get("include", ["0"])[0] or 0)
                    resp = coleccion([vista_cda(r) for r in elegidas])
                    resp["includes"] = includes_de(elegidas, prof)
                    return self.responder(200, resp)
                elegidas = [r for r in entries.values()
                            if (not ct or r["contentType"] == ct) and cumple_filtros(r, r["fields"], q)]
                elegidas.sort(key=lambda r: r["createdAt"], reverse=True)
                return self.responder(200, coleccion([vista_cma(r) for r in elegidas]))
            m = re.fullmatch(r"/(entries|assets)/([^/]+)", sub)
            if m:
                r = (entries if m.group(1) == "entries" else assets).get(m.group(2))
                if not r:
                    return error(self, 404, "NotFound", "no existe")
                if es_cda:
                    if not r["published"]:
                        return error(self, 404, "NotFound", "no publicado")
                    return self.responder(200, vista_cda(r))
                return self.responder(200, vista_cma(r))
        return error(self, 404, "NotFound", "ruta desconocida")

    # -- POST --
    def do_POST(self):
        path, _ = self.ruta()
        datos = self.cuerpo()
        if datos is None:
            return error(self, 413, "RequestEntityTooLarge", "archivo demasiado grande")
        if re.fullmatch(r"/upload/spaces/[^/]+/uploads", path):
            uid = nuevo_id()
            with lock:
                uploads[uid] = datos
            return self.responder(201, {"sys": {"id": uid, "type": "Upload"}})

        m = re.fullmatch(r"/spaces/[^/]+/environments/[^/]+/(entries|assets)", path)
        if not m:
            return error(self, 404, "NotFound", "ruta desconocida")
        try:
            body = json.loads(datos or b"{}")
        except ValueError:
            return error(self, 400, "BadRequest", "JSON inválido")
        fields = body.get("fields") or {}
        with lock:
            if m.group(1) == "entries":
                ct = self.headers.get("X-Contentful-Content-Type")
                if not ct:
                    return error(self, 422, "ValidationFailed", "falta X-Contentful-Content-Type")
                r = nuevo_registro("Entry", ct, fields)
                entries[r["id"]] = r
            else:
                r = nuevo_registro("Asset", None, fields)
                assets[r["id"]] = r
            return self.responder(201, vista_cma(r))

    # -- PUT --
    def do_PUT(self):
        path, _ = self.ruta()
        datos = self.cuerpo() or b""
        m = re.fullmatch(r"/spaces/[^/]+/environments/[^/]+/(entries|assets)/([^/]+)(/published|/files/[^/]+/process)?", path)
        if not m:
            return error(self, 404, "NotFound", "ruta desconocida")
        coleccion_ = entries if m.group(1) == "entries" else assets
        accion = m.group(3) or ""
        with lock:
            r = coleccion_.get(m.group(2))
            if not r:
                return error(self, 404, "NotFound", "no existe")
            if not self.version_ok(r):
                return None
            if accion == "/published":
                r["published"] = json.loads(json.dumps(r["fields"]))
                r["publishedVersion"] = r["version"]
            elif accion.endswith("/process"):
                for loc, archivo in (r["fields"].get("file") or {}).items():
                    origen = (archivo.pop("uploadFrom", None) or {}).get("sys", {}).get("id", "")
                    nombre = archivo.get("fileName", "archivo")
                    archivo["url"] = "%s/files/%s/%s" % (URL_PUBLICA.replace("http:", "", 1), origen, nombre)
                    archivo["details"] = {"size": len(uploads.get(origen, b""))}
            else:
                try:
                    r["fields"] = (json.loads(datos or b"{}").get("fields")) or {}
                except ValueError:
                    return error(self, 400, "BadRequest", "JSON inválido")
            r["version"] += 1
            r["updatedAt"] = ahora()
            return self.responder(200, vista_cma(r))

    # -- DELETE --
    def do_DELETE(self):
        path, _ = self.ruta()
        m = re.fullmatch(r"/spaces/[^/]+/environments/[^/]+/(entries|assets)/([^/]+)(/published)?", path)
        if not m:
            return error(self, 404, "NotFound", "ruta desconocida")
        coleccion_ = entries if m.group(1) == "entries" else assets
        with lock:
            r = coleccion_.get(m.group(2))
            if not r:
                return error(self, 404, "NotFound", "no existe")
            if m.group(3):
                if not r["published"]:
                    return error(self, 400, "BadRequest", "no está publicado")
                r["published"] = None
                r["publishedVersion"] = 0
                r["version"] += 1
                r["updatedAt"] = ahora()
                return self.responder(200, vista_cma(r))
            if r["published"]:
                return error(self, 400, "BadRequest", "hay que despublicar antes de borrar")
            del coleccion_[r["id"]]
            return self.responder(204)


def sembrar():
    for rid, nombre, descripcion in SEMILLA_AREAS:
        r = nuevo_registro("Entry", "trainingArea",
                           {"name": {LOCALE: nombre}, "description": {LOCALE: descripcion}}, rid=rid)
        r["published"] = json.loads(json.dumps(r["fields"]))
        r["publishedVersion"] = 1
        r["version"] = 2
        entries[rid] = r


def main():
    global URL_PUBLICA
    p = argparse.ArgumentParser()
    p.add_argument("--puerto", type=int, default=8080)
    p.add_argument("--url-publica", default="http://localhost:18095")
    a = p.parse_args()
    URL_PUBLICA = a.url_publica.rstrip("/")
    sembrar()
    print("Contentful falso escuchando en :%d" % a.puerto, flush=True)
    ThreadingHTTPServer(("0.0.0.0", a.puerto), Handler).serve_forever()


if __name__ == "__main__":
    main()
