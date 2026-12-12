import { Injectable, NgZone, inject, signal } from "@angular/core";

export type InAppNotificationVariant =
  | "security"
  | "education"
  | "labor"
  | "campaigns"
  | "human_promotion"
  | "calendar"
  | "system"
  | "error"
  | "warning"
  | "success";

export type InAppNotificationPriority = "low" | "normal" | "high" | "critical";

export type InAppNotificationSource = "push" | "polling" | "error" | "system";

export interface InAppPushNotification {
  id: string;
  dedupeKey?: string;
  recipientId?: string;
  title: string;
  message: string;
  variant: InAppNotificationVariant;
  priority: InAppNotificationPriority;
  isCritical: boolean;
  actionUrl?: string;
  actionLabel?: string;
  source: InAppNotificationSource;
  createdAt: number;
  durationMs: number;
  paused: boolean;
}

export interface EnqueueInAppNotificationInput {
  id?: string;
  dedupeKey?: string;
  recipientId?: string;
  title: string;
  message: string;
  variant?: string;
  priority?: string;
  isCritical?: boolean;
  actionUrl?: string;
  actionLabel?: string;
  source?: InAppNotificationSource;
  durationMs?: number;
}

const VALID_VARIANTS = new Set<InAppNotificationVariant>([
  "security",
  "education",
  "labor",
  "campaigns",
  "human_promotion",
  "calendar",
  "system",
  "error",
  "warning",
  "success",
]);

const VALID_PRIORITIES = new Set<InAppNotificationPriority>([
  "low",
  "normal",
  "high",
  "critical",
]);

const DEDUPE_TTL_MS = 60_000;
const MAX_QUEUE_SIZE = 10;

interface TimerState {
  handle: ReturnType<typeof setTimeout> | null;
  startedAt: number;
  remainingMs: number;
}

/**
 * Sanitizes an action URL to allow only safe internal application routes.
 * Prevents open redirects and javascript:/data: protocol injection.
 */
export function sanitizeInternalActionUrl(raw?: string): string | undefined {
  if (!raw) {
    return undefined;
  }
  const trimmed = raw.trim();
  if (!trimmed) {
    return undefined;
  }
  if (trimmed.startsWith("/") && !trimmed.startsWith("//")) {
    return trimmed;
  }
  if (typeof window !== "undefined") {
    try {
      const parsed = new URL(trimmed);
      if (parsed.origin === window.location.origin) {
        return `${parsed.pathname}${parsed.search}${parsed.hash}`;
      }
    } catch {
      return undefined;
    }
  }
  return undefined;
}

@Injectable({
  providedIn: "root",
})
export class InAppNotificationService {
  private readonly zone = inject(NgZone);
  private readonly itemsSignal = signal<InAppPushNotification[]>([]);
  private readonly timers = new Map<string, TimerState>();
  private readonly seenDedupeKeys = new Map<string, number>();
  private sequence = 0;

  readonly notifications = this.itemsSignal.asReadonly();

  /**
   * Enqueues a new top slide-down notification with deduplication and auto-dismiss.
   * Returns the created notification ID, or null if deduplicated.
   */
  push(input: EnqueueInAppNotificationInput): string | null {
    const now = Date.now();
    this.pruneExpiredDedupeKeys(now);

    const dedupeKey = input.dedupeKey?.trim() || input.id?.trim();
    if (dedupeKey && this.seenDedupeKeys.has(dedupeKey)) {
      return null;
    }

    const variant = this.normalizeVariant(input.variant);
    const priority = this.normalizePriority(input.priority);
    const isCritical =
      Boolean(input.isCritical) ||
      priority === "critical" ||
      variant === "security";
    const durationMs =
      input.durationMs ??
      this.resolveDefaultDuration(variant, priority, isCritical);

    const id = input.id?.trim() || `inapp-${now}-${++this.sequence}`;
    const item: InAppPushNotification = {
      id,
      dedupeKey,
      recipientId: input.recipientId?.trim() || undefined,
      title: input.title.trim() || "Buen Vivir",
      message: input.message.trim(),
      variant,
      priority,
      isCritical,
      actionUrl: sanitizeInternalActionUrl(input.actionUrl),
      actionLabel: input.actionLabel?.trim() || undefined,
      source: input.source ?? "system",
      createdAt: now,
      durationMs,
      paused: false,
    };

    if (dedupeKey) {
      this.seenDedupeKeys.set(dedupeKey, now + DEDUPE_TTL_MS);
    }

    this.zone.run(() => {
      this.itemsSignal.update((current) => {
        const next = [
          item,
          ...current.filter((existing) => existing.id !== id),
        ];
        if (next.length > MAX_QUEUE_SIZE) {
          const evicted = next.slice(MAX_QUEUE_SIZE);
          for (const removed of evicted) {
            this.clearTimer(removed.id);
          }
          return next.slice(0, MAX_QUEUE_SIZE);
        }
        return next;
      });
    });

    if (durationMs > 0) {
      this.scheduleTimer(id, durationMs);
    }

    return id;
  }

  /**
   * Convenience helper to show a clear Spanish error banner from the top of the viewport.
   */
  pushError(
    title: string,
    message: string,
    options?: {
      dedupeKey?: string;
      actionUrl?: string;
      actionLabel?: string;
      durationMs?: number;
    },
  ): string | null {
    return this.push({
      title,
      message,
      variant: "error",
      priority: "high",
      source: "error",
      dedupeKey: options?.dedupeKey ?? `err:${title}:${message}`,
      actionUrl: options?.actionUrl,
      actionLabel: options?.actionLabel,
      durationMs: options?.durationMs ?? 7000,
    });
  }

  /**
   * Convenience helper to show a warning banner from the top of the viewport.
   */
  pushWarning(
    title: string,
    message: string,
    options?: { dedupeKey?: string; durationMs?: number },
  ): string | null {
    return this.push({
      title,
      message,
      variant: "warning",
      priority: "normal",
      source: "system",
      dedupeKey: options?.dedupeKey ?? `warn:${title}:${message}`,
      durationMs: options?.durationMs ?? 5500,
    });
  }

  /**
   * Pauses auto-dismiss countdown while the user hovers, focuses, or drags a banner.
   */
  pause(id: string): void {
    const timer = this.timers.get(id);
    if (!timer?.handle) {
      return;
    }
    clearTimeout(timer.handle);
    timer.handle = null;
    const elapsed = Date.now() - timer.startedAt;
    timer.remainingMs = Math.max(800, timer.remainingMs - elapsed);
    this.updatePausedState(id, true);
  }

  /**
   * Resumes a previously paused auto-dismiss timer.
   */
  resume(id: string): void {
    const timer = this.timers.get(id);
    if (!timer || timer.handle || timer.remainingMs <= 0) {
      return;
    }
    this.updatePausedState(id, false);
    this.scheduleTimer(id, timer.remainingMs);
  }

  /**
   * Removes a single notification by ID.
   */
  dismiss(id: string): void {
    this.clearTimer(id);
    this.zone.run(() => {
      this.itemsSignal.update((current) =>
        current.filter((item) => item.id !== id),
      );
    });
  }

  /**
   * Dismisses the most recent notification (e.g., on Escape key).
   */
  dismissLatest(): void {
    const latest = this.itemsSignal()[0];
    if (latest) {
      this.dismiss(latest.id);
    }
  }

  /**
   * Clears all active notifications, timers, and deduplication memory (e.g., on logout).
   */
  clearAll(): void {
    for (const id of Array.from(this.timers.keys())) {
      this.clearTimer(id);
    }
    this.seenDedupeKeys.clear();
    this.zone.run(() => {
      this.itemsSignal.set([]);
    });
  }

  private scheduleTimer(id: string, durationMs: number): void {
    this.clearTimer(id);
    const state: TimerState = {
      handle: null,
      startedAt: Date.now(),
      remainingMs: durationMs,
    };
    this.zone.runOutsideAngular(() => {
      state.handle = setTimeout(() => {
        this.dismiss(id);
      }, durationMs);
    });
    this.timers.set(id, state);
  }

  private clearTimer(id: string): void {
    const state = this.timers.get(id);
    if (state?.handle) {
      clearTimeout(state.handle);
    }
    this.timers.delete(id);
  }

  private updatePausedState(id: string, paused: boolean): void {
    this.zone.run(() => {
      this.itemsSignal.update((current) =>
        current.map((item) => (item.id === id ? { ...item, paused } : item)),
      );
    });
  }

  private pruneExpiredDedupeKeys(now: number): void {
    for (const [key, expiresAt] of this.seenDedupeKeys.entries()) {
      if (expiresAt <= now) {
        this.seenDedupeKeys.delete(key);
      }
    }
  }

  private normalizeVariant(raw?: string): InAppNotificationVariant {
    const value = (raw ?? "system").toLowerCase() as InAppNotificationVariant;
    return VALID_VARIANTS.has(value) ? value : "system";
  }

  private normalizePriority(raw?: string): InAppNotificationPriority {
    const value = (raw ?? "normal").toLowerCase() as InAppNotificationPriority;
    return VALID_PRIORITIES.has(value) ? value : "normal";
  }

  private resolveDefaultDuration(
    variant: InAppNotificationVariant,
    priority: InAppNotificationPriority,
    isCritical: boolean,
  ): number {
    if (isCritical) {
      return 9000;
    }
    if (variant === "error" || priority === "high") {
      return 7000;
    }
    return 5000;
  }
}
