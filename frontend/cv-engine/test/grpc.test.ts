import { createHmac } from "node:crypto";
import http2 from "node:http2";
import { Buffer } from "node:buffer";
import { describe, expect, it } from "vitest";
import {
  GRPC_RENDER_PDF_PATH,
  decodeGrpcFrame,
  decodeRenderPDFRequest,
  decodeRenderPDFResponse,
  encodeGrpcFrame,
  encodeRenderPDFRequest,
  encodeRenderPDFResponse,
  handleGrpcStream,
  verifyServiceJWT,
} from "../src/renderer/grpc";

function signHS256(secret: string, claims: Record<string, unknown>, alg = "HS256"): string {
  const header = Buffer.from(JSON.stringify({ alg, typ: "JWT" })).toString("base64url");
  const payload = Buffer.from(JSON.stringify(claims)).toString("base64url");
  const sig = createHmac("sha256", secret).update(`${header}.${payload}`).digest("base64url");
  return `${header}.${payload}.${sig}`;
}

describe("cv-renderer gRPC wire codec & JWT auth", () => {
  it("round-trips RenderPDFRequest and RenderPDFResponse protobuf payloads", () => {
    // Arrange
    const cvJson = Buffer.from(JSON.stringify({ title: "Mi CV", data: { basics: { name: "Ana" } } }));

    // Act
    const encodedReq = encodeRenderPDFRequest({
      cvJson,
      template: "onyx",
      pictureUrl: "https://example.com/pic.png",
      primaryColor: "#112233",
    });
    const decodedReq = decodeRenderPDFRequest(encodedReq);
    const pdfSample = Buffer.from("%PDF-1.7 sample bytes");
    const framed = encodeGrpcFrame(encodeRenderPDFResponse(pdfSample));
    const decodedPdf = decodeRenderPDFResponse(decodeGrpcFrame(framed));

    // Assert
    expect(decodedReq.cvJson.toString("utf8")).toBe(cvJson.toString("utf8"));
    expect(decodedReq.template).toBe("onyx");
    expect(decodedReq.pictureUrl).toBe("https://example.com/pic.png");
    expect(decodedReq.primaryColor).toBe("#112233");
    expect(decodedPdf.toString("utf8")).toBe("%PDF-1.7 sample bytes");
  });

  it("verifies valid HS256 Service JWT and rejects forged or wrong-audience tokens", () => {
    // Arrange
    const secret = "test-service-jwt-secret-32-bytes";
    const now = Math.floor(Date.now() / 1000);
    const valid = signHS256(secret, { iss: "rxresume", aud: "cv-renderer", iat: now, exp: now + 60 });
    const wrongAud = signHS256(secret, { iss: "rxresume", aud: "auth", iat: now, exp: now + 60 });
    const algNone = signHS256(secret, { iss: "rxresume", aud: "cv-renderer", iat: now, exp: now + 60 }, "none");

    // Act & Assert
    expect(verifyServiceJWT(valid, secret, "cv-renderer").iss).toBe("rxresume");
    expect(() => verifyServiceJWT(wrongAud, secret, "cv-renderer")).toThrow();
    expect(() => verifyServiceJWT(algNone, secret, "cv-renderer")).toThrow();
    expect(() => verifyServiceJWT(valid, "wrong-secret", "cv-renderer")).toThrow();
  });

  it("serves a unary gRPC RenderPDF call over HTTP/2 with Service JWT enforcement", async () => {
    // Arrange
    const secret = "http2-grpc-test-secret";
    const expectedPdf = Buffer.from("%PDF-1.7 rendered-over-grpc");
    const server = http2.createServer();
    server.on("stream", (stream, headers) => {
      handleGrpcStream(stream, headers, {
        maxPayloadBytes: 1024 * 1024,
        serviceJwtSecret: secret,
        expectedAudience: "cv-renderer",
        renderPdf: async (req) => {
          const parsed = JSON.parse(req.cvJson.toString("utf8")) as { title?: string };
          expect(parsed.title).toBe("CV gRPC");
          return expectedPdf;
        },
      });
    });

    await new Promise<void>((resolve) => server.listen(0, "127.0.0.1", () => resolve()));
    const address = server.address();
    if (!address || typeof address === "string") throw new Error("unexpected address");

    const now = Math.floor(Date.now() / 1000);
    const token = signHS256(secret, { iss: "rxresume", aud: "cv-renderer", iat: now, exp: now + 60 });
    const reqFrame = encodeGrpcFrame(
      encodeRenderPDFRequest({ cvJson: Buffer.from(JSON.stringify({ title: "CV gRPC" })) }),
    );

    try {
      // Act: authorized call
      const client = http2.connect(`http://127.0.0.1:${address.port}`);
      const { body, grpcStatus } = await new Promise<{ body: Buffer; grpcStatus: string }>((resolve, reject) => {
        const req = client.request({
          ":method": "POST",
          ":path": GRPC_RENDER_PDF_PATH,
          "content-type": "application/grpc+proto",
          "x-service-authorization": `Bearer ${token}`,
        });
        const chunks: Buffer[] = [];
        let status = "";
        req.on("data", (c: Buffer) => chunks.push(c));
        req.on("trailers", (t) => {
          status = String(t["grpc-status"] ?? "");
        });
        req.on("response", (h) => {
          if (h["grpc-status"] !== undefined) status = String(h["grpc-status"]);
        });
        req.on("end", () => {
          client.close();
          resolve({ body: Buffer.concat(chunks), grpcStatus: status });
        });
        req.on("error", reject);
        req.end(reqFrame);
      });

      // Assert
      expect(grpcStatus).toBe("0");
      expect(decodeRenderPDFResponse(decodeGrpcFrame(body)).toString("utf8")).toBe(
        expectedPdf.toString("utf8"),
      );
    } finally {
      server.close();
    }
  });
});
