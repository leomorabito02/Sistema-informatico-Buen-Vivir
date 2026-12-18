"""Crea los usuarios de prueba del stack e2e (uno por rol).

Se registran por la API de auth (así nombre, email y teléfono quedan
cifrados como en el sistema real) y después se verifican y aprueban con SQL
en el Postgres e2e. El admin se registra como voluntario y se le cambia el
rol, porque el registro público no permite crear administradores.

Solo corre dentro de la red e2e: se niega si las direcciones no son las del
stack e2e (ver CONTROLES). Se corre con:
    docker compose --profile e2e-sembrar run --rm e2e-sembrar
"""

import json
import os
import sys
import time
import urllib.error
import urllib.request

import psycopg

AUTH_URL = os.environ.get("AUTH_URL", "")
DSN = os.environ.get("DATABASE_URL_AUTH", "")
DSN_NOTIF = os.environ.get("DATABASE_URL_NOTIFICATIONS", "")
PASSWORD = os.environ.get("E2E_PASSWORD", "")

# (clave, email, nombre, apellido, rol de registro, es externo, rol final)
USUARIOS = [
    ("admin", "e2e.admin@example.com", "Ana", "Admin", "volunteer", False, "role_admin"),
    ("voluntario", "e2e.voluntario@example.com", "Victor", "Voluntario", "volunteer", False, "role_volunteer"),
    ("docente", "e2e.docente@example.com", "Diana", "Docente", "teacher", False, "role_teacher"),
    ("docente_externo", "e2e.docente.externo@example.com", "Ernesto", "Externo", "teacher", True, "role_teacher"),
    ("participante", "bv.e2e.participante@gmail.com", "Paula", "Participante", "participant", False, "role_participant"),
    ("empresa", "e2e.empresa@example.com", "Emilia", "Empresa", "company", False, "role_company"),
]

TABLAS_PERFIL = ["participants", "teachers", "volunteers", "companies"]


def controles():
    """Corta si algo no apunta al stack e2e."""
    errores = []
    if AUTH_URL != "http://auth-service:8080":
        errores.append("AUTH_URL tiene que ser http://auth-service:8080 (alias de e2e-auth)")
    if "@e2e-postgres:5432/auth" not in DSN:
        errores.append("DATABASE_URL_AUTH tiene que apuntar a e2e-postgres:5432/auth")
    if "@e2e-postgres:5432/notifications" not in DSN_NOTIF:
        errores.append("DATABASE_URL_NOTIFICATIONS tiene que apuntar a e2e-postgres:5432/notifications")
    for prohibido in ("neon.tech", "amazonaws", "googleapis", "supabase"):
        if prohibido in DSN or prohibido in DSN_NOTIF or prohibido in AUTH_URL:
            errores.append("dirección prohibida: " + prohibido)
    if not PASSWORD:
        errores.append("falta E2E_PASSWORD")
    if errores:
        for e in errores:
            print("ABORTADO:", e)
        sys.exit(2)


def pedir(metodo, ruta, cuerpo=None):
    datos = json.dumps(cuerpo).encode() if cuerpo is not None else None
    req = urllib.request.Request(AUTH_URL + ruta, data=datos, method=metodo,
                                 headers={"Content-Type": "application/json"})
    try:
        with urllib.request.urlopen(req, timeout=20) as r:
            return r.status, json.loads(r.read() or b"{}")
    except urllib.error.HTTPError as e:
        try:
            return e.code, json.loads(e.read() or b"{}")
        except ValueError:
            return e.code, {}


def esperar_auth():
    for _ in range(60):
        try:
            with urllib.request.urlopen(AUTH_URL + "/health", timeout=3) as r:
                if r.status == 200:
                    return
        except (urllib.error.URLError, OSError):
            pass
        time.sleep(2)
    print("ABORTADO: auth no respondió /health en 2 minutos")
    sys.exit(3)


def registrar(email, nombre, apellido, rol, externo):
    cuerpo = {"first_name": nombre, "last_name": apellido, "email": email,
              "phone": "3510000000", "password": PASSWORD, "role": rol, "is_external": externo}
    if rol == "company":
        # La empresa se registra con CUIT obligatorio (dígito verificador válido).
        cuerpo["cuit"] = "30-71234567-1"
    for _ in range(12):
        status, resp = pedir("POST", "/api/v1/auth/register", cuerpo)
        if status == 429:
            time.sleep(10)
            continue
        if status == 201:
            return resp.get("user_id")
        if "ya existe" in str(resp.get("error", "")):
            return None
        print("ERROR al registrar %s: %s %s" % (email, status, resp))
        sys.exit(4)
    print("ERROR: auth siguió respondiendo 429 al registrar " + email)
    sys.exit(4)


def limpiar_notificaciones():
    """Borra los avisos que generó la siembra (bienvenida, verificación, cuentas
    pendientes) para que las pruebas arranquen con la campana vacía. Los avisos
    llegan por eventos unos segundos después del registro: espera a que el
    conteo quede quieto antes de borrar."""
    with psycopg.connect(DSN_NOTIF, autocommit=True) as db:
        anterior, quieto = -1, 0
        for _ in range(30):
            actual = db.execute("SELECT count(*) FROM notifications").fetchone()[0]
            quieto = quieto + 1 if actual == anterior else 0
            if quieto >= 3:
                break
            anterior = actual
            time.sleep(1)
        db.execute("DELETE FROM notification_recipients")
        borradas = db.execute("DELETE FROM notifications").rowcount
    print("notificaciones de la siembra borradas: %d" % borradas)


def main():
    controles()
    esperar_auth()
    with psycopg.connect(DSN, autocommit=True) as db:
        # El seed de auth no crea role_teacher.
        db.execute("""INSERT INTO roles (role_id, name, description, created_at, updated_at)
                      VALUES ('role_teacher', 'teacher', 'Docente', now(), now())
                      ON CONFLICT DO NOTHING""")
        creados = {}
        for clave, email, nombre, apellido, rol, externo, rol_final in USUARIOS:
            uid = registrar(email, nombre, apellido, rol, externo)
            if uid is None:
                print("ya existía: %-16s %s" % (clave, email))
                continue
            creados[clave] = (uid, rol_final)

        for clave, (uid, rol_final) in creados.items():
            db.execute("UPDATE users SET is_email_verified = true WHERE user_id = %s", (uid,))
            for tabla in TABLAS_PERFIL:
                db.execute("UPDATE %s SET approval_status = 'approved' WHERE user_id = %%s" % tabla, (uid,))
            if rol_final == "role_admin":
                db.execute("UPDATE users SET role_id = 'role_admin' WHERE user_id = %s", (uid,))
                db.execute("DELETE FROM volunteers WHERE user_id = %s", (uid,))
            print("creado:     %-16s %s" % (clave, uid))

    limpiar_notificaciones()

    print("\nUsuarios de prueba (contraseña: la de E2E_PASSWORD en docker-compose.yml):")
    for clave, email, *_ in USUARIOS:
        print("  %-16s %s" % (clave, email))


if __name__ == "__main__":
    main()
