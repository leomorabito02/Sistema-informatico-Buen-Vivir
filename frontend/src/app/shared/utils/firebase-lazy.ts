import type { FirebaseApp } from "firebase/app";
import type { Auth } from "firebase/auth";
import { environment } from "../../../environments/environment";

let firebaseAppPromise: Promise<FirebaseApp> | null = null;
let loadedFirebaseAuth: Auth | null = null;

/**
 * Lazily initializes and returns the singleton FirebaseApp instance.
 * Keeps Firebase SDK chunks out of the initial public landing bundle.
 */
export async function getFirebaseAppLazy(): Promise<FirebaseApp> {
  firebaseAppPromise ??= import("firebase/app").then(
    ({ getApps, initializeApp }) =>
      getApps().length > 0 ? getApps()[0] : initializeApp(environment.firebase),
  );
  return firebaseAppPromise;
}

/**
 * Opens Google Sign-In popup on demand and returns the Firebase ID token and UID.
 */
export async function signInWithGooglePopupLazy(): Promise<{
  idToken: string;
  googleId: string;
}> {
  const [app, authModule] = await Promise.all([
    getFirebaseAppLazy(),
    import("firebase/auth"),
  ]);
  const auth = authModule.getAuth(app);
  loadedFirebaseAuth = auth;
  const provider = new authModule.GoogleAuthProvider();
  const credential = await authModule.signInWithPopup(auth, provider);
  const idToken = await credential.user.getIdToken();
  return { idToken, googleId: credential.user.uid };
}

/**
 * Signs out of Firebase Auth only if the auth SDK was already loaded in this session.
 */
export async function signOutFirebaseIfLoaded(): Promise<void> {
  if (!loadedFirebaseAuth) {
    return;
  }
  const { signOut } = await import("firebase/auth");
  await signOut(loadedFirebaseAuth);
}

/**
 * Lazily loads Firebase Messaging and obtains the browser FCM registration token.
 */
export async function requestFcmTokenLazy(
  vapidKey: string,
  serviceWorkerRegistration: ServiceWorkerRegistration,
): Promise<string> {
  const [app, messagingModule] = await Promise.all([
    getFirebaseAppLazy(),
    import("firebase/messaging"),
  ]);
  const messaging = messagingModule.getMessaging(app);
  const options = { vapidKey, serviceWorkerRegistration };
  return messagingModule.getToken(messaging, options); // NOSONAR: official Firebase web FCM API
}

/**
 * Lazily loads Firebase Messaging and returns the Messaging instance and foreground listener.
 */
export async function getFirebaseMessagingLazy() {
  const [app, messagingModule] = await Promise.all([
    getFirebaseAppLazy(),
    import("firebase/messaging"),
  ]);
  return {
    messaging: messagingModule.getMessaging(app),
    onMessage: messagingModule.onMessage,
  };
}
