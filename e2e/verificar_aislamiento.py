"""Control de aislamiento del stack e2e.

Revisa los contenedores e2e-* que están corriendo y falla (código 1) si
alguno podría llegar a datos reales. Solo lee: usa docker inspect y prueba
desde adentro de dos contenedores que no haya salida a internet.

Uso (desde la raíz del repo): python e2e/verificar_aislamiento.py
"""

import json
import subprocess
import sys

# Servicios con código propio (Go): tienen que usar los emuladores.
BACKENDS = ["e2e-auth", "e2e-education", "e2e-labor", "e2e-ph", "e2e-dashboard",
            "e2e-campaigns", "e2e-notifications", "e2e-rxresume"]
# Los únicos que pueden estar en la red con internet.
CON_RED_PUBLICA = {"e2e-gateway", "e2e-frontend", "e2e-contentful"}
EMULADORES = {
    "FIRESTORE_EMULATOR_HOST": "e2e-firestore:8080",
    "PUBSUB_EMULATOR_HOST": "e2e-pubsub:8086",
    "STORAGE_EMULATOR_HOST": "e2e-gcs:4443",
    "FIREBASE_AUTH_EMULATOR_HOST": "e2e-sin-firebase:9099",
}
# Variables que tienen que estar vacías o no existir.
VACIAS = ["GOOGLE_APPLICATION_CREDENTIALS", "GOOGLE_APPLICATION_CREDENTIALS_BASE64",
          "FIREBASE_CREDENTIALS_JSON", "FIREBASE_CREDENTIALS_BASE64", "ENCRYPTION_KEYS_SECRET",
          "ENCRYPTION_KEY_SECRET", "RESEND_API_KEY", "OPENAI_API_KEY", "WORKER_IMPACT_URL",
          "WORKER_SYNC_TOKEN"]
# Textos que no pueden aparecer en ninguna variable.
PROHIBIDOS = ["neon.tech", "ceibuenvivir", ".run.app", "googleapis.com", "contentful.com",
              "workers.dev", "resend.com"]
# Lo único que se puede montar desde el repo.
MONTAJES_PERMITIDOS = ["e2e/postgres/init.sql", "infra/pubsub", "e2e/gcs",
                       "e2e/contentful-falso/servidor.py", "api-gateway/nginx.conf",
                       "e2e/frontend-env.js"]

fallas = []


def ok(msg):
    print("[OK]    " + msg)


def falla(msg):
    fallas.append(msg)
    print("[FALLA] " + msg)


def docker(*args):
    r = subprocess.run(["docker", *args], capture_output=True, text=True, encoding="utf-8")
    return r.returncode, r.stdout.strip()


def contenedores_e2e():
    _, out = docker("compose", "--profile", "e2e", "ps", "--format", "{{.Service}} {{.Name}}")
    res = {}
    for linea in out.splitlines():
        servicio, _, nombre = linea.partition(" ")
        if servicio.startswith("e2e-"):
            res[servicio] = nombre
    return res


def main():
    conts = contenedores_e2e()
    faltan = [b for b in BACKENDS if b not in conts]
    if faltan:
        falla("no están corriendo: " + ", ".join(faltan))
    else:
        ok("los %d backends e2e están corriendo" % len(BACKENDS))

    redes_internas = set()
    for servicio, nombre in sorted(conts.items()):
        _, raw = docker("inspect", nombre)
        info = json.loads(raw)[0]
        env = dict(e.split("=", 1) for e in info["Config"]["Env"] if "=" in e)

        for clave, valor in env.items():
            for p in PROHIBIDOS:
                if p in valor.lower():
                    falla("%s: %s contiene '%s'" % (servicio, clave, p))
        for clave in VACIAS:
            if env.get(clave, "").strip():
                falla("%s: %s no está vacía" % (servicio, clave))
        for clave, valor in env.items():
            if clave.startswith("DATABASE_URL") and valor and "@e2e-postgres:5432/" not in valor:
                falla("%s: %s no apunta a e2e-postgres" % (servicio, clave))

        if servicio in BACKENDS:
            if env.get("APP_ENV") != "local":
                falla("%s: APP_ENV no es local" % servicio)
            for clave, esperado in EMULADORES.items():
                if env.get(clave) != esperado:
                    falla("%s: %s=%r (tiene que ser %s)" % (servicio, clave, env.get(clave), esperado))

        for m in info.get("Mounts", []):
            origen = m.get("Source", "").replace("\\", "/")
            if m.get("Type") != "bind":
                continue
            if not any(origen.endswith(p) for p in MONTAJES_PERMITIDOS):
                falla("%s: monta algo no permitido: %s" % (servicio, origen))

        redes = info["NetworkSettings"]["Networks"]
        for red in redes:
            if red.endswith("_e2e-interna"):
                redes_internas.add(red)
            elif red.endswith("_e2e-publica"):
                if servicio not in CON_RED_PUBLICA:
                    falla("%s: está en la red con internet (%s)" % (servicio, red))
            else:
                falla("%s: está en una red que no es del stack e2e (%s)" % (servicio, red))

    if not fallas:
        ok("variables: sin credenciales, sin direcciones reales, emuladores y Postgres e2e")
        ok("montajes: solo archivos de e2e/, infra/pubsub y nginx.conf")

    for red in sorted(redes_internas):
        _, interna = docker("network", "inspect", red, "--format", "{{.Internal}}")
        if interna == "true":
            ok("la red %s no tiene salida a internet (internal=true)" % red)
        else:
            falla("la red %s SÍ tiene salida a internet" % red)

    for servicio in ("e2e-auth", "e2e-education"):
        if servicio not in conts:
            continue
        code, _ = docker("exec", conts[servicio], "wget", "-q", "-T", "5", "-O", "/dev/null",
                         "https://www.google.com")
        if code == 0:
            falla("%s llegó a internet (wget a google.com funcionó)" % servicio)
        else:
            ok("%s no llega a internet (wget a google.com falló, como debe)" % servicio)

    if fallas:
        print("\nAISLAMIENTO: FALLA (%d problemas). No sembrar ni correr pruebas." % len(fallas))
        sys.exit(1)
    print("\nAISLAMIENTO: OK")


if __name__ == "__main__":
    main()
