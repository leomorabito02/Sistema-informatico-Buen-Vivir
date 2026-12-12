/**
 * Cloudflare Worker for Landing Page Impact Counters (KV)
 */
export default {
  async fetch(request, env) {
    const url = new URL(request.url);

    // Handle CORS preflight
    if (request.method === "OPTIONS") {
      return new Response(null, {
        status: 204,
        headers: {
          "Access-Control-Allow-Origin": "*",
          "Access-Control-Allow-Methods": "GET, POST, OPTIONS",
          "Access-Control-Allow-Headers":
            "Content-Type, Authorization, X-Skip-Global-Error, X-Skip-500-Redirect",
        },
      });
    }

    // GET /api/impact -> Retrieve stats from KV Edge
    if (request.method === "GET" && url.pathname === "/api/impact") {
      return handleGetImpact(env);
    }

    // POST /api/impact/update -> Update stats in KV (Secured by Bearer token)
    if (request.method === "POST" && url.pathname === "/api/impact/update") {
      return handleUpdateImpact(request, env);
    }

    return new Response(JSON.stringify({ error: "Not Found" }), {
      status: 404,
      headers: { "Content-Type": "application/json" },
    });
  },
};

async function handleGetImpact(env) {
  const kvData = await env.IMPACT_KV.get("impact_stats");
  const defaultStats = {
    activeParticipants: 0,
    volunteers: 0,
    courses: 0,
    updatedAt: new Date().toISOString(),
  };

  const body = kvData || JSON.stringify(defaultStats);

  return new Response(body, {
    status: 200,
    headers: {
      "Content-Type": "application/json",
      "Access-Control-Allow-Origin": "*",
      "Cache-Control": "public, max-age=60, s-maxage=300",
    },
  });
}

async function handleUpdateImpact(request, env) {
  const expectedToken = env.WORKER_SYNC_TOKEN;
  if (!expectedToken || typeof expectedToken !== "string" || expectedToken.trim() === "") {
    console.error("WORKER_SYNC_TOKEN secret is not configured");
    return new Response(JSON.stringify({ error: "Service misconfigured" }), {
      status: 500,
      headers: { "Content-Type": "application/json" },
    });
  }

  const authHeader = request.headers.get("Authorization") || "";
  const providedToken = authHeader.startsWith("Bearer ") ? authHeader.slice(7) : "";
  const authorized = providedToken !== "" && (await timingSafeEqualString(providedToken, expectedToken));

  if (!authorized) {
    return new Response(JSON.stringify({ error: "Unauthorized" }), {
      status: 401,
      headers: { "Content-Type": "application/json" },
    });
  }

  try {
    const payload = await request.json();
    const existingStats = await readExistingImpactStats(env);

    const stats = {
      activeParticipants: payload.activeParticipants ?? existingStats.activeParticipants ?? 0,
      volunteers: payload.volunteers ?? existingStats.volunteers ?? 0,
      courses: payload.courses ?? existingStats.courses ?? 0,
      updatedAt: new Date().toISOString(),
    };

    await env.IMPACT_KV.put("impact_stats", JSON.stringify(stats));

    return new Response(JSON.stringify({ success: true, stats }), {
      status: 200,
      headers: {
        "Content-Type": "application/json",
        "Access-Control-Allow-Origin": "*",
      },
    });
  } catch (err) {
    console.error("Error updating impact stats payload:", err);
    return new Response(JSON.stringify({ error: "Invalid JSON payload" }), {
      status: 400,
      headers: { "Content-Type": "application/json" },
    });
  }
}

async function readExistingImpactStats(env) {
  const rawKvData = await env.IMPACT_KV.get("impact_stats");
  if (!rawKvData) {
    return {};
  }
  try {
    return JSON.parse(rawKvData);
  } catch {
    return {};
  }
}

/**
 * Constant-time string comparison using SHA-256 digests to avoid leaking
 * token length or prefix timing information.
 */
async function timingSafeEqualString(a, b) {
  const encoder = new TextEncoder();
  const [digestA, digestB] = await Promise.all([
    crypto.subtle.digest("SHA-256", encoder.encode(a)),
    crypto.subtle.digest("SHA-256", encoder.encode(b)),
  ]);
  const viewA = new Uint8Array(digestA);
  const viewB = new Uint8Array(digestB);
  let diff = 0;
  for (let i = 0; i < viewA.length; i++) {
    diff |= viewA[i] ^ viewB[i];
  }
  return diff === 0;
}
