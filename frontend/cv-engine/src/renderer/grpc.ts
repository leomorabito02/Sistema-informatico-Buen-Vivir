import { createHmac, timingSafeEqual } from "node:crypto";
import type { IncomingHttpHeaders, ServerHttp2Stream } from "node:http2";
import { Buffer } from "node:buffer";

export const GRPC_RENDER_PDF_PATH = "/cvrenderer.CVRendererService/RenderPDF";
const SERVICE_JWT_CLOCK_SKEW_SEC = 30;

export const GRPC_STATUS = {
  OK: 0,
  INVALID_ARGUMENT: 3,
  RESOURCE_EXHAUSTED: 8,
  UNIMPLEMENTED: 12,
  INTERNAL: 13,
  UNAUTHENTICATED: 16,
} as const;

export interface DecodedRenderPDFRequest {
  cvJson: Buffer;
  template?: string;
  pictureUrl?: string;
  primaryColor?: string;
}

export interface ServiceJWTClaims {
  iss?: string;
  sub?: string;
  aud?: string;
  iat?: number;
  nbf?: number;
  exp?: number;
}

function encodeVarint(value: number): Buffer {
  const bytes: number[] = [];
  let v = value >>> 0;
  while (v >= 0x80) {
    bytes.push((v & 0x7f) | 0x80);
    v >>>= 7;
  }
  bytes.push(v);
  return Buffer.from(bytes);
}

function decodeVarint(buf: Buffer, offset: number): { value: number; next: number } {
  let result = 0;
  let shift = 0;
  let pos = offset;
  while (pos < buf.length) {
    const byte = buf[pos++];
    result |= (byte & 0x7f) << shift;
    if ((byte & 0x80) === 0) {
      return { value: result >>> 0, next: pos };
    }
    shift += 7;
    if (shift > 35) {
      throw new Error("protobuf varint overflow");
    }
  }
  throw new Error("truncated protobuf varint");
}

function skipField(buf: Buffer, offset: number, wireType: number): number {
  switch (wireType) {
    case 0:
      return decodeVarint(buf, offset).next;
    case 1:
      if (offset + 8 > buf.length) throw new Error("truncated 64-bit field");
      return offset + 8;
    case 2: {
      const { value: len, next } = decodeVarint(buf, offset);
      if (next + len > buf.length) throw new Error("truncated length-delimited field");
      return next + len;
    }
    case 5:
      if (offset + 4 > buf.length) throw new Error("truncated 32-bit field");
      return offset + 4;
    default:
      throw new Error(`unsupported protobuf wire type ${wireType}`);
  }
}

/**
 * Decodes a cvrenderer.RenderPDFRequest protobuf message from binary wire format.
 */
export function decodeRenderPDFRequest(buf: Buffer): DecodedRenderPDFRequest {
  let offset = 0;
  let cvJson: Buffer = Buffer.alloc(0);
  let template: string | undefined;
  let pictureUrl: string | undefined;
  let primaryColor: string | undefined;

  while (offset < buf.length) {
    const { value: tag, next: afterTag } = decodeVarint(buf, offset);
    offset = afterTag;
    const fieldNumber = tag >>> 3;
    const wireType = tag & 0x7;

    if (wireType === 2 && fieldNumber >= 1 && fieldNumber <= 4) {
      const { value: len, next: dataStart } = decodeVarint(buf, offset);
      const dataEnd = dataStart + len;
      if (dataEnd > buf.length) {
        throw new Error("truncated protobuf field payload");
      }
      const slice = buf.subarray(dataStart, dataEnd);
      if (fieldNumber === 1) {
        cvJson = Buffer.from(slice);
      } else if (fieldNumber === 2) {
        template = slice.toString("utf8") || undefined;
      } else if (fieldNumber === 3) {
        pictureUrl = slice.toString("utf8") || undefined;
      } else if (fieldNumber === 4) {
        primaryColor = slice.toString("utf8") || undefined;
      }
      offset = dataEnd;
    } else {
      offset = skipField(buf, offset, wireType);
    }
  }

  return { cvJson, template, pictureUrl, primaryColor };
}

/**
 * Encodes a cvrenderer.RenderPDFRequest protobuf message (used in tests and tooling).
 */
export function encodeRenderPDFRequest(req: DecodedRenderPDFRequest): Buffer {
  const parts: Buffer[] = [];
  if (req.cvJson.length > 0) {
    parts.push(Buffer.from([0x0a]), encodeVarint(req.cvJson.length), req.cvJson);
  }
  if (req.template) {
    const b = Buffer.from(req.template, "utf8");
    parts.push(Buffer.from([0x12]), encodeVarint(b.length), b);
  }
  if (req.pictureUrl) {
    const b = Buffer.from(req.pictureUrl, "utf8");
    parts.push(Buffer.from([0x1a]), encodeVarint(b.length), b);
  }
  if (req.primaryColor) {
    const b = Buffer.from(req.primaryColor, "utf8");
    parts.push(Buffer.from([0x22]), encodeVarint(b.length), b);
  }
  return Buffer.concat(parts);
}

/**
 * Encodes a cvrenderer.RenderPDFResponse protobuf message (field 1 = bytes pdf_bytes).
 */
export function encodeRenderPDFResponse(pdfBytes: Buffer): Buffer {
  if (pdfBytes.length === 0) {
    return Buffer.alloc(0);
  }
  return Buffer.concat([Buffer.from([0x0a]), encodeVarint(pdfBytes.length), pdfBytes]);
}

/**
 * Decodes a cvrenderer.RenderPDFResponse protobuf message.
 */
export function decodeRenderPDFResponse(buf: Buffer): Buffer {
  let offset = 0;
  let pdfBytes: Buffer = Buffer.alloc(0);
  while (offset < buf.length) {
    const { value: tag, next: afterTag } = decodeVarint(buf, offset);
    offset = afterTag;
    const fieldNumber = tag >>> 3;
    const wireType = tag & 0x7;
    if (fieldNumber === 1 && wireType === 2) {
      const { value: len, next: dataStart } = decodeVarint(buf, offset);
      const dataEnd = dataStart + len;
      if (dataEnd > buf.length) {
        throw new Error("truncated pdf_bytes payload");
      }
      pdfBytes = Buffer.from(buf.subarray(dataStart, dataEnd));
      offset = dataEnd;
    } else {
      offset = skipField(buf, offset, wireType);
    }
  }
  return pdfBytes;
}

/**
 * Wraps a serialized protobuf payload into a standard 5-byte gRPC Length-Prefixed-Message frame.
 */
export function encodeGrpcFrame(message: Buffer): Buffer {
  const header = Buffer.alloc(5);
  header.writeUInt8(0, 0); // uncompressed
  header.writeUInt32BE(message.length, 1);
  return Buffer.concat([header, message]);
}

/**
 * Extracts a single uncompressed protobuf message from a gRPC HTTP/2 request payload.
 */
export function decodeGrpcFrame(payload: Buffer): Buffer {
  if (payload.length < 5) {
    throw new Error("incomplete gRPC frame header");
  }
  const compressed = payload.readUInt8(0);
  if (compressed !== 0) {
    throw new Error("compressed gRPC frames are not supported");
  }
  const msgLen = payload.readUInt32BE(1);
  if (payload.length < 5 + msgLen) {
    throw new Error("truncated gRPC frame body");
  }
  return payload.subarray(5, 5 + msgLen);
}

/**
 * Verifies an HS256 internal service JWT compatible with pkg/transport.SignServiceJWT.
 */
export function verifyServiceJWT(
  token: string,
  secret: string,
  expectedAudience: string,
): ServiceJWTClaims {
  const trimmedSecret = secret.trim();
  if (!trimmedSecret) {
    throw new Error("service JWT secret is empty");
  }
  const parts = token.trim().split(".");
  if (parts.length !== 3) {
    throw new Error("malformed JWT");
  }

  const header = JSON.parse(Buffer.from(parts[0], "base64url").toString("utf8")) as {
    alg?: string;
    typ?: string;
  };
  if (header.alg !== "HS256") {
    throw new Error(`unexpected JWT algorithm ${String(header.alg)}`);
  }

  const actualSig = Buffer.from(parts[2], "base64url");
  const expectedSig = createHmac("sha256", trimmedSecret)
    .update(`${parts[0]}.${parts[1]}`)
    .digest();
  if (actualSig.length !== expectedSig.length || !timingSafeEqual(actualSig, expectedSig)) {
    throw new Error("invalid JWT signature");
  }

  const claims = JSON.parse(
    Buffer.from(parts[1], "base64url").toString("utf8"),
  ) as ServiceJWTClaims;
  const nowSec = Math.floor(Date.now() / 1000);
  if (!claims.exp || nowSec > claims.exp + SERVICE_JWT_CLOCK_SKEW_SEC) {
    throw new Error("JWT expired");
  }
  if (claims.nbf && nowSec + SERVICE_JWT_CLOCK_SKEW_SEC < claims.nbf) {
    throw new Error("JWT not yet valid");
  }
  if (expectedAudience && claims.aud !== expectedAudience) {
    throw new Error(`unexpected JWT audience ${String(claims.aud)}`);
  }
  return claims;
}

export interface GrpcHandlerOptions {
  maxPayloadBytes: number;
  serviceJwtSecret: string;
  expectedAudience: string;
  renderPdf: (req: DecodedRenderPDFRequest) => Promise<Buffer>;
  onError?: (err: unknown, correlationId: string) => void;
}

function sendGrpcError(stream: ServerHttp2Stream, statusCode: number, message: string): void {
  if (stream.closed || stream.destroyed) return;
  stream.respond({
    ":status": 200,
    "content-type": "application/grpc+proto",
    "grpc-status": String(statusCode),
    "grpc-message": encodeURIComponent(message),
  });
  stream.end();
}

function extractBearerToken(headers: IncomingHttpHeaders): string {
  const raw =
    (typeof headers["x-service-authorization"] === "string"
      ? headers["x-service-authorization"]
      : "") ||
    (typeof headers["authorization"] === "string" ? headers["authorization"] : "");
  const trimmed = raw.trim();
  if (trimmed.toLowerCase().startsWith("bearer ")) {
    return trimmed.slice(7).trim();
  }
  return trimmed;
}

/**
 * Handles a unary gRPC call on an HTTP/2 stream for /cvrenderer.CVRendererService/RenderPDF.
 */
export function handleGrpcStream(
  stream: ServerHttp2Stream,
  headers: IncomingHttpHeaders,
  opts: GrpcHandlerOptions,
): void {
  const path = String(headers[":path"] || "");
  const method = String(headers[":method"] || "");
  const correlationId = String(headers["x-correlation-id"] || "");

  if (method !== "POST" || path !== GRPC_RENDER_PDF_PATH) {
    sendGrpcError(stream, GRPC_STATUS.UNIMPLEMENTED, `unknown gRPC method ${path}`);
    return;
  }

  if (opts.serviceJwtSecret) {
    const token = extractBearerToken(headers);
    if (!token) {
      sendGrpcError(stream, GRPC_STATUS.UNAUTHENTICATED, "missing service authorization token");
      return;
    }
    try {
      verifyServiceJWT(token, opts.serviceJwtSecret, opts.expectedAudience);
    } catch (err) {
      const msg = err instanceof Error ? err.message : "invalid service token";
      sendGrpcError(stream, GRPC_STATUS.UNAUTHENTICATED, msg);
      return;
    }
  }

  const chunks: Buffer[] = [];
  let totalBytes = 0;
  let exceeded = false;

  stream.on("data", (chunk: Buffer | string) => {
    const buf = typeof chunk === "string" ? Buffer.from(chunk) : chunk;
    totalBytes += buf.length;
    if (totalBytes > opts.maxPayloadBytes) {
      exceeded = true;
      sendGrpcError(stream, GRPC_STATUS.RESOURCE_EXHAUSTED, "payload too large");
      stream.close();
      return;
    }
    chunks.push(buf);
  });

  stream.on("end", async () => {
    if (exceeded || stream.closed || stream.destroyed) return;
    try {
      const rawPayload = Buffer.concat(chunks);
      const msgBytes = decodeGrpcFrame(rawPayload);
      const req = decodeRenderPDFRequest(msgBytes);
      if (req.cvJson.length === 0) {
        sendGrpcError(stream, GRPC_STATUS.INVALID_ARGUMENT, "cv_json is required");
        return;
      }

      const pdfBytes = await opts.renderPdf(req);
      const responseFrame = encodeGrpcFrame(encodeRenderPDFResponse(pdfBytes));

      stream.respond(
        {
          ":status": 200,
          "content-type": "application/grpc+proto",
        },
        { waitForTrailers: true },
      );
      stream.on("wantTrailers", () => {
        stream.sendTrailers({ "grpc-status": String(GRPC_STATUS.OK) });
      });
      stream.end(responseFrame);
    } catch (err) {
      opts.onError?.(err, correlationId);
      const msg = err instanceof Error ? err.message : "failed to render PDF";
      sendGrpcError(stream, GRPC_STATUS.INTERNAL, msg);
    }
  });
}
