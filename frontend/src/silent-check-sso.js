// Loaded by silent-check-sso.html inside keycloak-js' hidden `check-sso`
// iframe. Forwards the redirect URL (with its token fragment) back to the
// parent SPA so keycloak-js can finish initialization.
//
// Kept as an external file so the SPA can use a strict CSP
// (`script-src 'self'` without 'unsafe-inline').
parent.postMessage(location.href, location.origin);
