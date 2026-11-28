import React from "react";
(globalThis as any).React = React;
import fs from "node:fs";
import http, { type IncomingMessage, type ServerResponse } from "node:http";
import http2, { type IncomingHttpHeaders, type ServerHttp2Stream } from "node:http2";
import type { Buffer } from "node:buffer";
import { generateCvPdfBuffer } from "../index";
import type { InternalCvData, InternalResume } from "../map-to-resume-data";
import type { Template } from "../../vendor/schema/templates";
import { handleGrpcStream, type DecodedRenderPDFRequest } from "./grpc";

interface NodeProcessLike {
  env?: Record<string, string | undefined>;
  memoryUsage?: () => { rss: number; heapUsed: number; heapTotal: number };
  on?: (signal: string, listener: () => void) => void;
  exit?: (code?: number) => void;
}

const nodeProcess = (globalThis as { process?: NodeProcessLike }).process;
const PORT = Number(nodeProcess?.env?.["PORT"] || 5005);
const GRPC_PORT = Number(nodeProcess?.env?.["GRPC_PORT"] || 50056);
const METRICS_ENABLED =
  (nodeProcess?.env?.["METRICS_ENABLED"] || "").toLowerCase() === "true";
const APP_ENV = (
  nodeProcess?.env?.["APP_ENV"] ||
  nodeProcess?.env?.["ENVIRONMENT"] ||
  nodeProcess?.env?.["NODE_ENV"] ||
  "development"
).toLowerCase();
const IS_STRICT_ENV =
  APP_ENV === "production" || APP_ENV === "prod" || APP_ENV === "testing" || APP_ENV === "staging";
const SERVICE_JWT_SECRET = (
  nodeProcess?.env?.["INTERNAL_GRPC_JWT_SECRET"] ||
  nodeProcess?.env?.["JWT_SECRET"] ||
  ""
).trim();
const GRPC_TLS_CERT_FILE = (nodeProcess?.env?.["GRPC_TLS_CERT_FILE"] || "").trim();
const GRPC_TLS_KEY_FILE = (nodeProcess?.env?.["GRPC_TLS_KEY_FILE"] || "").trim();
const GRPC_TLS_CA_FILE = (nodeProcess?.env?.["GRPC_TLS_CA_FILE"] || "").trim();
const GRPC_TLS_MODE = (() => {
  const configured = (nodeProcess?.env?.["GRPC_TLS_MODE"] || "").trim().toLowerCase();
  if (configured) return configured;
  if (IS_STRICT_ENV) return "h2c";
  if (GRPC_TLS_CERT_FILE && GRPC_TLS_KEY_FILE) return "mtls";
  return "insecure";
})();

const MAX_PAYLOAD_BYTES = 10 * 1024 * 1024; // 10MB limit
const STARTED_AT_MS = Date.now();
const DURATION_BUCKETS = [0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10, 30];

const httpRequests: Record<string, number> = {};
const renderBucketCounts = DURATION_BUCKETS.map(() => 0);
let renderDurationSum = 0;
let renderDurationCount = 0;
let inFlightRequests = 0;

function logJSON(
  severity: "INFO" | "WARNING" | "ERROR",
  message: string,
  extra: Record<string, unknown> = {},
): void {
  const payload = JSON.stringify({
    time: new Date().toISOString(),
    severity,
    service: "cv-renderer",
    env: APP_ENV,
    message,
    ...extra,
  });
  if (severity === "ERROR") {
    console.error(payload);
  } else {
    console.log(payload);
  }
}

if (IS_STRICT_ENV) {
  if (GRPC_TLS_MODE === "insecure") {
    logJSON("ERROR", "GRPC_TLS_MODE=insecure is forbidden in strict environments");
    nodeProcess?.exit?.(1);
  }
  if (!SERVICE_JWT_SECRET) {
    logJSON("ERROR", "INTERNAL_GRPC_JWT_SECRET is required in strict environments");
    nodeProcess?.exit?.(1);
  }
}

function statusClass(code: number): string {
  if (code >= 500) return "5xx";
  if (code >= 400) return "4xx";
  if (code >= 300) return "3xx";
  return "2xx";
}

function severityForStatus(code: number): "INFO" | "WARNING" | "ERROR" {
  if (code >= 500) return "ERROR";
  if (code >= 400) return "WARNING";
  return "INFO";
}

function recordHttpMetric(method: string, route: string, status: number, durationSec: number): void {
  const key = `${method}|${route}|${statusClass(status)}`;
  httpRequests[key] = (httpRequests[key] || 0) + 1;
  if (route === "/render" || route === "/grpc/RenderPDF") {
    renderDurationSum += durationSec;
    renderDurationCount += 1;
    for (let i = 0; i < DURATION_BUCKETS.length; i++) {
      if (durationSec <= DURATION_BUCKETS[i]) {
        renderBucketCounts[i] += 1;
      }
    }
  }
}

function renderPrometheusMetrics(): string {
  const lines: string[] = [
    "# HELP buenvivir_http_requests_total Total HTTP requests handled by the service.",
    "# TYPE buenvivir_http_requests_total counter",
  ];
  for (const key of Object.keys(httpRequests).sort((a, b) => a.localeCompare(b))) {
    const [method, route, sc] = key.split("|");
    lines.push(
      `buenvivir_http_requests_total{service="cv-renderer",method="${method}",route="${route}",status_class="${sc}"} ${httpRequests[key]}`,
    );
  }

  lines.push(
    "# HELP buenvivir_http_request_duration_seconds HTTP request latency distribution in seconds.",
    "# TYPE buenvivir_http_request_duration_seconds histogram",
  );
  for (let i = 0; i < DURATION_BUCKETS.length; i++) {
    lines.push(
      `buenvivir_http_request_duration_seconds_bucket{service="cv-renderer",method="POST",route="/render",le="${DURATION_BUCKETS[i]}"} ${renderBucketCounts[i]}`,
    );
  }
  lines.push(
    `buenvivir_http_request_duration_seconds_bucket{service="cv-renderer",method="POST",route="/render",le="+Inf"} ${renderDurationCount}`,
    `buenvivir_http_request_duration_seconds_sum{service="cv-renderer",method="POST",route="/render"} ${renderDurationSum}`,
    `buenvivir_http_request_duration_seconds_count{service="cv-renderer",method="POST",route="/render"} ${renderDurationCount}`,
    "# HELP buenvivir_http_requests_in_flight Current number of in-flight HTTP requests.",
    "# TYPE buenvivir_http_requests_in_flight gauge",
    `buenvivir_http_requests_in_flight{service="cv-renderer"} ${inFlightRequests}`,
  );

  const mem = nodeProcess?.memoryUsage?.();
  if (mem) {
    lines.push(
      "# HELP process_resident_memory_bytes Resident memory size in bytes.",
      "# TYPE process_resident_memory_bytes gauge",
      `process_resident_memory_bytes{service="cv-renderer"} ${mem.rss}`,
      "# HELP nodejs_heap_size_used_bytes Node.js heap used in bytes.",
      "# TYPE nodejs_heap_size_used_bytes gauge",
      `nodejs_heap_size_used_bytes{service="cv-renderer"} ${mem.heapUsed}`,
    );
  }

  const uptimeSec = ((Date.now() - STARTED_AT_MS) / 1000).toFixed(3);
  lines.push(
    "# HELP process_uptime_seconds Seconds since the service process started.",
    "# TYPE process_uptime_seconds gauge",
    `process_uptime_seconds{service="cv-renderer"} ${uptimeSec}`,
  );
  return lines.join("\n") + "\n";
}

interface RenderRequestBody {
  cv: InternalResume | InternalCvData;
  template?: Template;
  pictureUrl?: string;
  primaryColor?: string;
}

async function renderPdfFromGrpc(req: DecodedRenderPDFRequest): Promise<Buffer> {
  const startedAt = Date.now();
  inFlightRequests += 1;
  try {
    const cv = JSON.parse(req.cvJson.toString("utf8")) as InternalResume | InternalCvData;
    const pdfBuffer = await generateCvPdfBuffer(cv, {
      template: req.template as Template | undefined,
      pictureUrl: req.pictureUrl,
      primaryColor: req.primaryColor,
    });
    recordHttpMetric("POST", "/grpc/RenderPDF", 200, (Date.now() - startedAt) / 1000);
    return pdfBuffer;
  } catch (err) {
    recordHttpMetric("POST", "/grpc/RenderPDF", 500, (Date.now() - startedAt) / 1000);
    throw err;
  } finally {
    inFlightRequests = Math.max(0, inFlightRequests - 1);
  }
}

function dispatchGrpcStream(stream: ServerHttp2Stream, headers: IncomingHttpHeaders): void {
  const contentType = String(headers["content-type"] || "");
  const path = String(headers[":path"] || "");
  const method = String(headers[":method"] || "");

  if (contentType.startsWith("application/grpc")) {
    handleGrpcStream(stream, headers, {
      maxPayloadBytes: MAX_PAYLOAD_BYTES,
      serviceJwtSecret: SERVICE_JWT_SECRET,
      expectedAudience: "cv-renderer",
      renderPdf: renderPdfFromGrpc,
      onError: (err, correlationId) => {
        let errorMessage: string;
        if (err instanceof Error) {
          errorMessage = err.message;
        } else if (typeof err === "string") {
          errorMessage = err;
        } else {
          errorMessage = JSON.stringify(err);
        }
        logJSON("ERROR", "grpc_render_pdf_failed", {
          error: errorMessage,
          ...(correlationId ? { correlation_id: correlationId } : {}),
        });
      },
    });
    return;
  }

  if (method === "GET" && path === "/health") {
    stream.respond({
      ":status": 200,
      "content-type": "application/json",
      "x-content-type-options": "nosniff",
    });
    stream.end(JSON.stringify({ status: "ok", service: "cv-renderer", grpc: true }));
    return;
  }

  if (METRICS_ENABLED && method === "GET" && path === "/metrics") {
    stream.respond({
      ":status": 200,
      "content-type": "text/plain; version=0.0.4; charset=utf-8",
      "x-content-type-options": "nosniff",
    });
    stream.end(renderPrometheusMetrics());
    return;
  }

  stream.respond({
    ":status": 404,
    "content-type": "application/json",
    "x-content-type-options": "nosniff",
  });
  stream.end(JSON.stringify({ error: "Not found" }));
}

function handleHttp1Request(req: IncomingMessage, res: ServerResponse): void {
  res.setHeader("X-Content-Type-Options", "nosniff");

  if (METRICS_ENABLED && req.method === "GET" && req.url === "/metrics") {
    res.writeHead(200, { "Content-Type": "text/plain; version=0.0.4; charset=utf-8" });
    res.end(renderPrometheusMetrics());
    return;
  }

  const startedAt = Date.now();
  const correlationId = String(req.headers["x-correlation-id"] || "");
  if (correlationId) {
    res.setHeader("X-Correlation-ID", correlationId);
  }
  const method = req.method || "GET";
  const route = req.url === "/health" || req.url === "/render" ? req.url : "unmatched";

  inFlightRequests += 1;
  res.on("finish", () => {
    inFlightRequests = Math.max(0, inFlightRequests - 1);
    const elapsedMs = Date.now() - startedAt;
    recordHttpMetric(method, route, res.statusCode, elapsedMs / 1000);
    if (route === "/health" && res.statusCode < 400) {
      return;
    }
    logJSON(severityForStatus(res.statusCode), "http_request", {
      method,
      route,
      status: res.statusCode,
      latency_ms: elapsedMs,
      ...(correlationId ? { correlation_id: correlationId } : {}),
    });
  });

  if (req.method === "GET" && req.url === "/health") {
    res.writeHead(200, { "Content-Type": "application/json" });
    res.end(JSON.stringify({ status: "ok", service: "cv-renderer", grpc: true }));
    return;
  }

  // Keep HTTP /render only outside strict production environments for local diagnostics.
  if (!IS_STRICT_ENV && req.method === "POST" && req.url === "/render") {
    let rawBody = "";
    let receivedBytes = 0;

    req.on("data", (chunk: Buffer | string) => {
      receivedBytes += chunk.length;
      if (receivedBytes > MAX_PAYLOAD_BYTES) {
        res.writeHead(413, { "Content-Type": "application/json" });
        res.end(JSON.stringify({ error: "Payload too large" }));
        req.destroy();
        return;
      }
      rawBody += chunk;
    });

    req.on("end", async () => {
      try {
        if (!rawBody) {
          res.writeHead(400, { "Content-Type": "application/json" });
          res.end(JSON.stringify({ error: "Missing request body" }));
          return;
        }
        const body = JSON.parse(rawBody) as RenderRequestBody;
        if (!body.cv) {
          res.writeHead(400, { "Content-Type": "application/json" });
          res.end(JSON.stringify({ error: "Field 'cv' is required" }));
          return;
        }
        const pdfBuffer = await generateCvPdfBuffer(body.cv, {
          template: body.template,
          pictureUrl: body.pictureUrl,
          primaryColor: body.primaryColor,
        });
        res.writeHead(200, {
          "Content-Type": "application/pdf",
          "Content-Length": pdfBuffer.length,
          "Cache-Control": "no-cache",
        });
        res.end(pdfBuffer);
      } catch (err: any) {
        logJSON("ERROR", "render_pdf_failed", {
          error: err?.message || String(err),
          ...(correlationId ? { correlation_id: correlationId } : {}),
        });
        res.writeHead(500, { "Content-Type": "application/json" });
        res.end(JSON.stringify({ error: "Failed to render PDF", details: err?.message }));
      }
    });
    return;
  }

  res.writeHead(404, { "Content-Type": "application/json" });
  res.end(JSON.stringify({ error: "Not found" }));
}

const activeServers: Array<{ close: (cb?: () => void) => void }> = [];

if (GRPC_TLS_MODE === "h2c") {
  // Cloud Run (--use-http2): single-port HTTP/2 cleartext server serving gRPC + /health + /metrics.
  const h2Server = http2.createServer();
  h2Server.on("stream", dispatchGrpcStream);
  h2Server.listen(PORT, "0.0.0.0", () => {
    logJSON("INFO", "cv-renderer h2c gRPC server listening", {
      port: PORT,
      tls_mode: GRPC_TLS_MODE,
      metrics_enabled: METRICS_ENABLED,
    });
  });
  activeServers.push(h2Server);
} else {
  // Local/Docker: HTTP/1.1 health & metrics on PORT + dedicated gRPC HTTP/2 server on GRPC_PORT.
  const healthServer = http.createServer(handleHttp1Request);
  healthServer.listen(PORT, "0.0.0.0", () => {
    logJSON("INFO", "cv-renderer HTTP health server listening", {
      port: PORT,
      metrics_enabled: METRICS_ENABLED,
    });
  });
  activeServers.push(healthServer);

  let grpcServer: http2.Http2Server | http2.Http2SecureServer;
  if (GRPC_TLS_MODE === "mtls" || GRPC_TLS_MODE === "tls") {
    const tlsOptions: http2.SecureServerOptions = {
      key: fs.readFileSync(GRPC_TLS_KEY_FILE),
      cert: fs.readFileSync(GRPC_TLS_CERT_FILE),
      minVersion: "TLSv1.3",
      allowHTTP1: false,
    };
    if (GRPC_TLS_MODE === "mtls") {
      tlsOptions.ca = fs.readFileSync(GRPC_TLS_CA_FILE);
      tlsOptions.requestCert = true;
      tlsOptions.rejectUnauthorized = true;
    }
    grpcServer = http2.createSecureServer(tlsOptions);
  } else {
    grpcServer = http2.createServer();
  }
  grpcServer.on("stream", dispatchGrpcStream);
  grpcServer.listen(GRPC_PORT, "0.0.0.0", () => {
    logJSON("INFO", "cv-renderer gRPC server listening", {
      grpc_port: GRPC_PORT,
      tls_mode: GRPC_TLS_MODE,
    });
  });
  activeServers.push(grpcServer);
}

function shutdown(signal: string): void {
  logJSON("INFO", "graceful_shutdown_started", { signal });
  let remaining = activeServers.length;
  if (remaining === 0) {
    nodeProcess?.exit?.(0);
    return;
  }
  for (const srv of activeServers) {
    srv.close(() => {
      remaining -= 1;
      if (remaining <= 0) {
        nodeProcess?.exit?.(0);
      }
    });
  }
}

nodeProcess?.on?.("SIGTERM", () => shutdown("SIGTERM"));
nodeProcess?.on?.("SIGINT", () => shutdown("SIGINT"));
