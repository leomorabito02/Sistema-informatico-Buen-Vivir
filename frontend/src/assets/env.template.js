(function (window) {
  window.__env = window.__env || {};

  // Runtime URLs injected by the CD pipeline via envsubst
  window.__env.apiUrl = "${API_URL}";
  window.__env.workerImpactUrl = "${WORKER_IMPACT_URL}";
})(this);
