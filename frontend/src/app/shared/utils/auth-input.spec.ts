import { FormControl } from "@angular/forms";
import {
  AUTH_INPUT_LIMITS,
  noNullByteValidator,
  personNameValidator,
  phoneValidator,
  sanitizeEmailInput,
  sanitizePhoneInput,
  sanitizeTextInput,
  sanitizeTwofaCode,
} from "./auth-input";

describe("auth-input utilities", () => {
  it("should sanitize text, email, phone, and 2FA code inputs", () => {
    // Arrange
    const dirtyName = "  María  <script> José\u0000  ";
    const dirtyEmail = "  USER@Gmail.Com \n ";
    const dirtyPhone = " +54 (3547) <45>-6184 ";
    const dirtyCode = "12a34-5678";

    // Act
    const cleanName = sanitizeTextInput(dirtyName);
    const cleanEmail = sanitizeEmailInput(dirtyEmail);
    const cleanPhone = sanitizePhoneInput(dirtyPhone);
    const cleanCode = sanitizeTwofaCode(dirtyCode);

    // Assert
    expect(cleanName).toBe("María script José");
    expect(cleanEmail).toBe("user@gmail.com");
    expect(cleanPhone).toBe("+54 (3547) 45-6184");
    expect(cleanCode).toBe("123456");
  });

  it("should validate person names, phones, and null bytes consistently with backend limits", () => {
    // Arrange
    const validName = new FormControl("Ana Lucía");
    const invalidName = new FormControl("<Ana>");
    const validPhone = new FormControl("+54 9 3547 45-6184");
    const shortPhone = new FormControl("123");
    const nullPassword = new FormControl("abc\0def");

    // Act & Assert
    expect(personNameValidator(validName)).toBeNull();
    expect(personNameValidator(invalidName)).toEqual({ personName: true });
    expect(phoneValidator(validPhone)).toBeNull();
    expect(phoneValidator(shortPhone)).toEqual({ phone: true });
    expect(noNullByteValidator(nullPassword)).toEqual({ invalidChars: true });
    expect(AUTH_INPUT_LIMITS.passwordMax).toBe(72);
    expect(AUTH_INPUT_LIMITS.emailMax).toBe(254);
  });
});
