import { AbstractControl, ValidationErrors } from "@angular/forms";

/**
 * Character limits aligned with `auth` Go DTOs (`RegisterRequest`, `CheckCredentialsRequest`,
 * `CreateUserRequest`, `VerifyTwofaRequest`) and bcrypt's 72-byte password cap.
 */
export const AUTH_INPUT_LIMITS = {
  firstNameMin: 2,
  firstNameMax: 50,
  lastNameMin: 2,
  lastNameMax: 50,
  emailMax: 254,
  phoneMin: 6,
  phoneMax: 20,
  loginPasswordMin: 4,
  registerPasswordMin: 8,
  passwordMax: 72,
  twofaCodeLength: 6,
} as const;

const CONTROL_CHARS_TEST = /[\u0000-\u001F\u007F]/;
const CONTROL_CHARS_GLOBAL = /[\u0000-\u001F\u007F]/g;
const DISALLOWED_TEXT_CHARS_TEST = /[<>{}[\]]/;
const DISALLOWED_TEXT_CHARS_GLOBAL = /[<>{}[\]]/g;
const PHONE_PATTERN = /^[0-9+\-()\s]{6,20}$/;

function toSafeString(value: unknown): string {
  if (typeof value === "string") return value;
  if (typeof value === "number") return String(value);
  return "";
}

/**
 * Removes control characters and HTML/template delimiters (<>{}[]), collapses repeated
 * whitespace, and trims leading/trailing spaces.
 */
export function sanitizeTextInput(value: unknown): string {
  return toSafeString(value)
    .replace(CONTROL_CHARS_GLOBAL, "")
    .replace(DISALLOWED_TEXT_CHARS_GLOBAL, "")
    .replace(/\s+/g, " ")
    .trim();
}

/**
 * Removes control characters and whitespace from email inputs and normalizes to lowercase.
 */
export function sanitizeEmailInput(value: unknown): string {
  return toSafeString(value)
    .replace(CONTROL_CHARS_GLOBAL, "")
    .replace(/\s+/g, "")
    .trim()
    .toLowerCase();
}

/**
 * Strips control and non-phone characters, collapses spaces, and trims.
 */
export function sanitizePhoneInput(value: unknown): string {
  return toSafeString(value)
    .replace(CONTROL_CHARS_GLOBAL, "")
    .replace(/[^0-9+\-()\s]/g, "")
    .replace(/\s+/g, " ")
    .trim();
}

/**
 * Keeps only numeric digits up to the 6-digit 2FA code length.
 */
export function sanitizeTwofaCode(value: unknown): string {
  return toSafeString(value)
    .replace(/\D/g, "")
    .slice(0, AUTH_INPUT_LIMITS.twofaCodeLength);
}

/**
 * Validates that a person's name contains at least one letter and no control or markup delimiters.
 */
export function personNameValidator(
  control: AbstractControl,
): ValidationErrors | null {
  const raw = String(control.value ?? "");
  if (!raw.trim()) return null;
  if (CONTROL_CHARS_TEST.test(raw) || DISALLOWED_TEXT_CHARS_TEST.test(raw)) {
    return { personName: true };
  }
  const normalized = raw.replace(/\s+/g, " ").trim();
  return /\p{L}/u.test(normalized) ? null : { personName: true };
}

/**
 * Validates phone format (6..20 allowed phone characters with at least 6 digits), matching backend `phone` tag.
 */
export function phoneValidator(
  control: AbstractControl,
): ValidationErrors | null {
  const trimmed = String(control.value ?? "").trim();
  if (!trimmed) return null;
  if (!PHONE_PATTERN.test(trimmed)) {
    return { phone: true };
  }
  const digitCount = trimmed.replace(/\D/g, "").length;
  return digitCount >= AUTH_INPUT_LIMITS.phoneMin ? null : { phone: true };
}

/**
 * CUIT válido: 11 dígitos (con o sin guiones o espacios) y dígito
 * verificador correcto. Mismo control que NormalizeCUIT del backend.
 */
export function isValidCuit(value: unknown): boolean {
  const raw = String(value ?? "").trim();
  if (!/^[\d\s.-]+$/.test(raw)) return false;
  const d = raw.replace(/\D/g, "").split("").map(Number);
  if (d.length !== 11) return false;
  const pesos = [5, 4, 3, 2, 7, 6, 5, 4, 3, 2];
  const suma = pesos.reduce((acc, p, i) => acc + d[i] * p, 0);
  let verificador = 11 - (suma % 11);
  if (verificador === 11) verificador = 0;
  return verificador !== 10 && verificador === d[10];
}

/**
 * Rejects null bytes in passwords without trimming spaces.
 */
export function noNullByteValidator(
  control: AbstractControl,
): ValidationErrors | null {
  const raw = String(control.value ?? "");
  return raw.includes("\0") ? { invalidChars: true } : null;
}
