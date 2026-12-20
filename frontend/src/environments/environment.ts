declare global {
  interface Window {
    __env?: {
      apiUrl?: string;
      educationApiUrl?: string;
      workerImpactUrl?: string;
    };
  }
}

/** Resolves the public Impact Worker URL, ignoring empty or unexpanded template placeholders. */
function resolveWorkerImpactUrl(): string {
  const configured = window.__env?.workerImpactUrl?.trim();
  if (configured && !configured.startsWith("${")) {
    return configured;
  }
  return "https://buen-vivir-impact-staging.leonardomorabito02.workers.dev/api/impact";
}

export const environment = {
  production: false,
  mockAuth: false,
  apiUrl: window.__env?.apiUrl,
  // Base del microservicio de Educación. Vacío = mismo origen (útil detrás
  // del api-gateway o del proxy de `ng serve -c local`).
  educationApiUrl: window.__env?.educationApiUrl ?? "",
  workerImpactUrl: resolveWorkerImpactUrl(),
  firebase: {
    projectId: "ceibuenvivir",
    appId: "1:429506836254:web:45f5eb50d86f074323bb0f",
    storageBucket: "ceibuenvivir.firebasestorage.app",
    apiKey: "AIzaSyDMdBkILiOSgqTq5ZD2VmrsPtYm7aU5bzc",
    authDomain: "ceibuenvivir.firebaseapp.com",
    messagingSenderId: "429506836254",
    measurementId: "G-4C2KCQ3MNT",
    firebaseVapidKey:
      "BIDsxZWpgrdpe84FWgzqLxknJcUaEAoWo47uaH7FjufV-IfWDobgglQDA1w6_2o6gHeddZ8dg5bLH5coAHLZLhs",
  },
};
