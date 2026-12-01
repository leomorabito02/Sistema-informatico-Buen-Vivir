// Configuración del frontend en el stack e2e: reemplaza a assets/env.js
// dentro del contenedor e2e-frontend. Apunta al gateway e2e (18080). La URL
// del Worker de impacto apunta a una dirección que no existe para que la
// landing no consulte el Worker real de Cloudflare.
(function (window) {
  window.__env = window.__env || {};
  window.__env.apiUrl = "http://localhost:18080";
  window.__env.workerImpactUrl = "http://localhost:18080/e2e-sin-worker";
})(this);
