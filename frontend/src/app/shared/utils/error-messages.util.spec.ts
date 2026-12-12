import { HttpErrorResponse } from "@angular/common/http";
import {
  buildFetchSpanishError,
  resolveHttpErrorMessage,
  resolvePushErrorMessage,
} from "./error-messages.util";

describe("error-messages.util", () => {
  describe("resolvePushErrorMessage", () => {
    it("should map permission_denied to a clear Spanish message", () => {
      // Arrange & Act
      const result = resolvePushErrorMessage("permission_denied");

      // Assert
      expect(result.title).toContain("bloqueadas");
      expect(result.message).toContain("candado");
    });

    it("should prioritize Firebase messaging/permission-blocked code", () => {
      // Arrange
      const firebaseError = { code: "messaging/permission-blocked" };

      // Act
      const result = resolvePushErrorMessage("token_failed", firebaseError);

      // Assert
      expect(result.title).toContain("bloqueadas");
    });

    it("should map Firebase unsupported-browser code", () => {
      // Arrange
      const firebaseError = { code: "messaging/unsupported-browser" };

      // Act
      const result = resolvePushErrorMessage("token_failed", firebaseError);

      // Assert
      expect(result.title).toContain("no disponibles");
    });

    it("should map ios_pwa_required with installation guidance", () => {
      // Arrange & Act
      const result = resolvePushErrorMessage("ios_pwa_required");

      // Assert
      expect(result.message).toContain("pantalla de inicio");
    });
  });

  describe("resolveHttpErrorMessage", () => {
    it("should translate known English backend error messages to Spanish", () => {
      // Arrange
      const httpError = new HttpErrorResponse({
        status: 404,
        error: { error: "notification not found" },
      });

      // Act
      const result = resolveHttpErrorMessage(httpError);

      // Assert
      expect(result.title).toBe("Notificación no encontrada");
      expect(result.message).toContain("no existe");
    });

    it("should preserve clear Spanish backend messages", () => {
      // Arrange
      const httpError = new HttpErrorResponse({
        status: 400,
        error: { error: "El correo ya se encuentra registrado." },
      });

      // Act
      const result = resolveHttpErrorMessage(httpError);

      // Assert
      expect(result.message).toBe("El correo ya se encuentra registrado.");
    });

    it("should mask raw technical errors and fall back to status mapping", () => {
      // Arrange
      const httpError = new HttpErrorResponse({
        status: 500,
        error: { error: "pq: duplicate key value violates unique constraint" },
      });

      // Act
      const result = resolveHttpErrorMessage(httpError);

      // Assert
      expect(result.title).toBe("Error del servidor");
      expect(result.message).not.toContain("pq:");
    });

    it("should translate Failed to fetch network errors", () => {
      // Arrange
      const err = new TypeError("Failed to fetch");

      // Act
      const result = resolveHttpErrorMessage(err);

      // Assert
      expect(result.title).toBe("Sin conexión con el servidor");
      expect(result.message).toContain("conexión a internet");
    });
  });

  describe("buildFetchSpanishError", () => {
    it("should parse JSON backend error and translate English message", async () => {
      // Arrange
      const res = new Response(
        JSON.stringify({ error: "invalid request body" }),
        {
          status: 400,
          headers: { "Content-Type": "application/json" },
        },
      );

      // Act
      const err = await buildFetchSpanishError(res, "Error al guardar");

      // Assert
      expect(err.status).toBe(400);
      expect(err.title).toBe("Error al guardar");
      expect(err.message).toContain("No pudimos procesar");
    });

    it("should map 500 response without JSON body to Spanish", async () => {
      // Arrange
      const res = new Response(null, { status: 500 });

      // Act
      const err = await buildFetchSpanishError(res);

      // Assert
      expect(err.status).toBe(500);
      expect(err.message).toContain("servidor");
    });
  });
});
