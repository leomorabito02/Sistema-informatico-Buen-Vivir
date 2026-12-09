# Pruebas de punta a punta (e2e)

Un entorno completo del sistema (los 9 servicios, el gateway y el frontend)
que corre en la compu **sin tocar ningún dato real**. Sirve para probar
recorridos enteros como los haría una persona: entrar, crear un curso,
inscribir, aprobar una oferta, etc.

## Por qué hace falta un entorno aparte

El stack Docker de todos los días usa las bases reales (Neon y Firestore),
compartidas con el entorno de testing. Una prueba que crea datos ensuciaría
esas bases. Este entorno tiene sus propias bases, vacías, que se borran al
bajarlo.

## Qué es real y qué es de mentira

| Pieza | En el entorno e2e |
|---|---|
| Código de los servicios y del frontend | El real, el mismo del repo |
| Postgres (auth, notifications, rxresume) | Un Postgres propio (`e2e-postgres`), vacío en cada arranque |
| Firestore | Emulador oficial de Google |
| Pub/Sub (eventos entre servicios) | Emulador oficial, con las mismas suscripciones que en GCP |
| Cloud Storage (fotos, entregas, PDF) | Servidor falso (`fake-gcs-server`) |
| Contentful (cursos, áreas, materiales) | Servidor falso propio (`contentful-falso/`) |
| Emails, push, IA, Worker de Cloudflare | Apagados (sin claves) |

## Cómo se garantiza que no toque nada real

1. **Sin credenciales.** Los servicios e2e no leen ningún `.env`: todas las
   variables están escritas en `docker-compose.yml` y son de prueba.
   Sin credenciales de Google, aunque algo intentara ir a GCP, Google lo
   rechazaría.
2. **Proyecto inventado.** Usan el proyecto `buenvivir-e2e`, que no existe.
3. **Sin internet.** Los servicios están en la red `e2e-interna`, marcada
   `internal: true`: Docker no les da salida a internet.
4. **Control antes de usarlo.** `verificar_aislamiento.py` revisa cada
   contenedor (variables, archivos montados, redes) y prueba desde adentro
   que no se llega a internet. Si algo falla, no se siembran datos.

Además Educación solo acepta las direcciones de Contentful falsas con
`APP_ENV=local`: en testing o producción no arranca si las ve.

## Cómo se usa

Desde la raíz del repo, en Git Bash:

```bash
bash e2e/levantar.sh   # levanta, controla el aislamiento y crea los usuarios
bash e2e/bajar.sh      # baja y borra todo lo e2e
```

- Frontend: http://localhost:14200
- Gateway: http://localhost:18080

Puede estar levantado a la vez que el stack habitual (usa otros puertos),
pero entre los dos usan mucha memoria.

**No usar** `docker compose --profile e2e up` ni `--profile e2e down` sin
nombrar servicios: con un perfil activo, compose también levanta (o baja) el
stack habitual. Los scripts nombran solo los servicios `e2e-*`.

## Usuarios de prueba

Contraseña de todos: `Prueba-E2e#Local`.

| Rol | Email |
|---|---|
| Administrador | e2e.admin@example.com |
| Voluntario | e2e.voluntario@example.com |
| Docente | e2e.docente@example.com |
| Docente externo | e2e.docente.externo@example.com |
| Participante | bv.e2e.participante@gmail.com |
| Empresa | e2e.empresa@example.com |

`example.com` es un dominio reservado que no recibe correos. El participante
usa Gmail porque el sistema lo exige para ese rol; igual no sale ningún email
(no hay clave de Resend ni internet).

El Contentful falso arranca con tres áreas formativas: Oficios, Informática y
Huerta y ambiente.

## Las pruebas (Playwright)

Están en `e2e/playwright/`, con sus propias dependencias (no se mezclan con
las del frontend). Usan el **Chrome instalado** en la compu: el Chromium que
trae Playwright 1.48 es viejo y no guarda las cookies de sesión en
`http://localhost`.

```bash
cd e2e/playwright
npm install         # solo la primera vez
npm test            # corre todas las pruebas
npm run reporte     # abre el reporte HTML (reporte/html)
npx playwright test tests/02-educacion.spec.ts   # un solo archivo
```

Antes de cada corrida, Playwright vuelve a ejecutar
`verificar_aislamiento.py`: si da FALLA, no corre ninguna prueba. Además el
navegador **bloquea todo pedido que no sea al stack e2e** (`red.ts`): ni
desde el navegador se puede llegar a un servicio externo.

Para una corrida que se use como evidencia, conviene empezar con el entorno
vacío (`bash e2e/bajar.sh` y `bash e2e/levantar.sh`): cada corrida deja
datos `[E2E]` y, con horas de corridas acumuladas, las pantallas se vuelven
lentas.

### Qué prueba cada archivo

| Archivo | Pruebas | Recorrido | HU |
|---|---|---|---|
| `acceso` | 9 | Cada rol entra y ve solo su menú; entrar por URL a una pantalla de otro rol no se puede | HU-02, HU-06 |
| `publico` | 3 | Landing, campañas sin sesión y login | HU-50 |
| `accesibilidad` | 2 | axe-core (WCAG 2.1 AA) sobre login y landing | — |
| `01-registro` | 5 | Registro de voluntario y empresa, aprobación, rechazo con eliminación (desde lista y modal de edición) y re-registro; participante sin Gmail | HU-01, HU-12, HU-38 |
| `02-educacion` | 9 | El docente crea y edita un curso, el admin lo publica e inscribe a la participante, ella entrega una actividad, el docente ve asistencia y seguimiento; búsqueda por nombre y área; baja de un borrador | HU-14 a 16, HU-18 a 20, HU-27, HU-28 |
| `03-insercion-laboral` | 9 | La empresa publica una oferta, queda pendiente y la participante no la ve, el admin la aprueba, la participante la encuentra y se postula, la empresa ve a la postulante; CV en PDF; baja de la oferta | HU-38 a 43, HU-45, HU-46 |
| `04-promocion-humana` | 10 | El voluntario crea y edita la ficha y registra avances, con y sin fotos; la participante ve solo los visibles; PDF de la ficha; auditoría | HU-29 a 37 |
| `05-campanas` | 6 | Borrador que no se ve en público, edición, publicación, búsqueda sin sesión, baja | HU-47 a 51 |
| `06-dashboard` | 4 | Indicadores de todos los módulos, gráficas, filtros y PDF con historial | HU-52 a 55 |
| `07-calendario` | 13 | El docente crea un evento, los invitados reciben el aviso y lo ven, los demás no; recordatorio, avisos desactivados, edición y cancelación; celular y accesibilidad | HU-63 a 65 |

Cada corrida crea sus propios datos con un nombre único (`[E2E] Curso …`),
así se puede correr muchas veces seguidas. Dentro de cada archivo las
pruebas van en orden y comparten esos datos (un curso, una oferta, una
ficha).

### Qué se simula y por qué

- **El clic en el enlace del email de verificación:** en e2e no salen
  emails y el código del enlace solo viaja en el email (en la base queda su
  hash). `helpers.ts` marca el email como verificado en el Postgres e2e.
- **La participante de Promoción Humana:** cada participante tiene una sola
  ficha, así que cada corrida crea una nueva (registro por la API y
  aprobación en el Postgres e2e). El registro y la aprobación por pantalla
  ya los prueba `01-registro`.
- **Fuera de alcance:** login con Google (Google bloquea los navegadores
  automatizados), emails, push y la sugerencia de habilidades con IA.

### Lo que encontraron estas pruebas

Errores que ninguna prueba unitaria podía ver, porque cada pieza por
separado funcionaba:

- Una cuenta **pendiente de aprobación** que intentaba entrar volvía al
  login sin ningún aviso (la pantalla de aviso pedía una sesión que la
  cuenta no tiene). Corregido en el frontend.
- Una cuenta **rechazada** al registrarse se elimina (baja lógica del
  usuario y su perfil): desaparece del listado, no puede iniciar sesión y
  permite volver a registrarse con el mismo correo. (Para cuentas históricas
  ya marcadas como rechazadas sin baja lógica se conserva `ACCOUNT_REJECTED`.)
- El límite de pedidos por IP de auth también contaba la **validación del
  token** que el gateway hace en cada pedido: una sola persona navegando
  rápido llegaba al límite y veía errores 500. En e2e el límite se sube con
  `RATE_LIMIT_POR_MINUTO` (en testing y producción se ignora); el arreglo de
  fondo quedó en `docs/PENDIENTES.md`.
- Botones de solo ícono sin nombre en "Gestión de cursos", buscador del
  catálogo sin etiqueta y paginador anunciado en inglés (accesibilidad).
  Corregidos.
