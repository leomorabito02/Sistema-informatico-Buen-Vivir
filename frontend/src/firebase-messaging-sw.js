importScripts(
  "https://www.gstatic.com/firebasejs/10.12.0/firebase-app-compat.js",
  "https://www.gstatic.com/firebasejs/10.12.0/firebase-messaging-compat.js",
);

firebase.initializeApp({
  projectId: "ceibuenvivir",
  appId: "1:429506836254:web:45f5eb50d86f074323bb0f",
  storageBucket: "ceibuenvivir.firebasestorage.app",
  apiKey: "AIzaSyDMdBkILiOSgqTq5ZD2VmrsPtYm7aU5bzc",
  authDomain: "ceibuenvivir.firebaseapp.com",
  messagingSenderId: "429506836254",
  measurementId: "G-4C2KCQ3MNT",
});

const messaging = firebase.messaging();

function sanitizeTargetUrl(rawUrl) {
  if (!rawUrl || typeof rawUrl !== "string") {
    return "/dashboard/notificaciones";
  }
  const trimmed = rawUrl.trim();
  if (trimmed.startsWith("/") && !trimmed.startsWith("//")) {
    return trimmed;
  }
  try {
    const parsed = new URL(trimmed);
    if (parsed.origin === self.location.origin) {
      return `${parsed.pathname}${parsed.search}${parsed.hash}`;
    }
  } catch {
    // Fallback to notifications center for malformed URLs.
  }
  return "/dashboard/notificaciones";
}

messaging.onBackgroundMessage((payload) => {
  const data = payload.data || {};
  const notification = payload.notification || data;
  const title = notification.title || "Buen Vivir";
  const body = notification.body || notification.message || "";
  const tag = data.notification_id || data.recipient_id || "bv-push";

  self.registration.showNotification(title, {
    body,
    icon: notification.icon || "/assets/icons/icon-192x192.png",
    badge: "/assets/icons/icon-72x72.png",
    tag,
    renotify: true,
    data,
  });

  if (self.navigator && typeof self.navigator.setAppBadge === "function") {
    self.navigator.setAppBadge().catch(() => {});
  }
});

self.addEventListener("notificationclick", (event) => {
  event.notification.close();
  const rawData = event.notification.data || {};
  const fcmData = rawData.FCM_MSG?.data || {};
  const targetUrl = sanitizeTargetUrl(
    rawData.action_url || fcmData.action_url || "/dashboard/notificaciones",
  );
  const recipientId = rawData.recipient_id || fcmData.recipient_id || "";

  event.waitUntil(
    clients
      .matchAll({ type: "window", includeUncontrolled: true })
      .then((clientList) => {
        for (const client of clientList) {
          if (
            client.url?.startsWith(self.location.origin) &&
            "focus" in client
          ) {
            client.postMessage({
              type: "PUSH_NOTIFICATION_CLICK",
              actionUrl: targetUrl,
              recipientId,
            });
            return client.focus();
          }
        }
        if (clients.openWindow) {
          return clients.openWindow(targetUrl);
        }
        return undefined;
      }),
  );
});
