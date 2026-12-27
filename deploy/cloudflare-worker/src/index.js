// Binols 7.2.2 Neural Mesh — Cloudflare Workers + KV 24/7 Free Inbox Hub
// Zero external runtime dependencies (pure Web Standards + WebCrypto Ed25519/SHA-256).
// Compatible byte-for-byte with Binols 7.2.2 POST /v1/contribute (compat_contribute.go).
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0

const MAX_PAYLOAD_BYTES = 512 * 1024; // 512 KiB (matches Binols LoRA v3 limit)
const MAX_CLOCK_SKEW_SEC = 900;       // ±15 min (matches hub/server.go)
const DEFAULT_POW_DIFFICULTY = 12;    // 12 leading zero bits
const KV_TTL_SECONDS = 60 * 86400;    // 60 days retention in KV
const LATEST_PACK_URL =
  "https://github.com/gm0230199-design/BinECU/releases/latest/download/latest.bpack";

const CANONICAL_LORA_LAYERS = [
  "in.A", "in.B",
  "res1.A", "res1.B",
  "res2.A", "res2.B",
  "res3.A", "res3.B",
  "res4.A", "res4.B",
  "ecu.A", "ecu.B",
  "map.A", "map.B",
  "fmt.A", "fmt.B",
  "anom.A", "anom.B",
];

// Lightweight per-isolate rate limiter (zero KV writes burned on bursts)
const ipHits = new Map();
const nodeHits = new Map();
const IP_WINDOW_MS = 60_000;
const IP_MAX_PER_MIN = 15;
const NODE_WINDOW_MS = 60_000;
const NODE_MAX_PER_MIN = 4;

function checkRateLimit(map, key, maxHits, windowMs, nowMs) {
  let rec = map.get(key);
  if (!rec || nowMs - rec.start >= windowMs) {
    rec = { start: nowMs, count: 0 };
  }
  rec.count++;
  map.set(key, rec);
  if (map.size > 4096) {
    for (const [k, v] of map) {
      if (nowMs - v.start >= windowMs) map.delete(k);
    }
  }
  return rec.count <= maxHits;
}

function hexToBytes(hex) {
  if (typeof hex !== "string" || hex.length === 0 || hex.length % 2 !== 0) return null;
  if (!/^[0-9a-fA-F]+$/.test(hex)) return null;
  const out = new Uint8Array(hex.length / 2);
  for (let i = 0; i < out.length; i++) {
    out[i] = parseInt(hex.slice(i * 2, i * 2 + 2), 16);
  }
  return out;
}

function bytesToHex(bytes) {
  let s = "";
  for (let i = 0; i < bytes.length; i++) {
    s += bytes[i].toString(16).padStart(2, "0");
  }
  return s;
}

function u64LE(n) {
  const b = new Uint8Array(8);
  const v = new DataView(b.buffer);
  v.setBigUint64(0, BigInt.asUintN(64, BigInt(n)), true);
  return b;
}

function u16LE(n) {
  const b = new Uint8Array(2);
  const v = new DataView(b.buffer);
  v.setUint16(0, Number(n) & 0xffff, true);
  return b;
}

function concatBytes(chunks) {
  let total = 0;
  for (const c of chunks) total += c.length;
  const out = new Uint8Array(total);
  let off = 0;
  for (const c of chunks) {
    out.set(c, off);
    off += c.length;
  }
  return out;
}

function leadingZeroBits(bytes) {
  let total = 0;
  for (let i = 0; i < bytes.length; i++) {
    const b = bytes[i];
    if (b === 0) {
      total += 8;
      continue;
    }
    total += Math.clz32(b) - 24;
    break;
  }
  return total;
}

function timingSafeEqualStr(a, b) {
  if (typeof a !== "string" || typeof b !== "string") return false;
  const te = new TextEncoder();
  const ba = te.encode(a);
  const bb = te.encode(b);
  if (ba.length !== bb.length) return false;
  let diff = 0;
  for (let i = 0; i < ba.length; i++) diff |= ba[i] ^ bb[i];
  return diff === 0;
}

// Extracts raw JSON value slice for a top-level key in a JSON object without re-serializing,
// preserving Go json.Marshal field order byte-for-byte for SHA-256 content hash verification.
function extractTopLevelRawJSON(src, targetKey) {
  let i = 0;
  const n = src.length;
  const skipWS = () => {
    while (i < n && (src[i] === " " || src[i] === "\t" || src[i] === "\r" || src[i] === "\n")) i++;
  };
  const readString = () => {
    const start = i;
    if (src[i] !== '"') return null;
    i++;
    while (i < n) {
      const ch = src[i++];
      if (ch === "\\") {
        i++;
      } else if (ch === '"') {
        return src.slice(start, i);
      }
    }
    return null;
  };
  const skipValue = () => {
    skipWS();
    const start = i;
    if (i >= n) return null;
    const ch = src[i];
    if (ch === '"') {
      readString();
      return src.slice(start, i);
    }
    if (ch === "{" || ch === "[") {
      let depth = 0;
      while (i < n) {
        const c = src[i];
        if (c === '"') {
          readString();
          continue;
        }
        if (c === "{" || c === "[") depth++;
        else if (c === "}" || c === "]") {
          depth--;
          if (depth === 0) {
            i++;
            return src.slice(start, i);
          }
        }
        i++;
      }
      return null;
    }
    while (i < n && src[i] !== "," && src[i] !== "}" && src[i] !== "]" && !/\s/.test(src[i])) i++;
    return src.slice(start, i);
  };

  skipWS();
  if (src[i] !== "{") return null;
  i++;
  while (i < n) {
    skipWS();
    if (src[i] === "}") return null;
    const keyLit = readString();
    if (!keyLit) return null;
    let keyName;
    try {
      keyName = JSON.parse(keyLit);
    } catch {
      return null;
    }
    skipWS();
    if (src[i] !== ":") return null;
    i++;
    const rawVal = skipValue();
    if (rawVal === null) return null;
    if (keyName === targetKey) return rawVal;
    skipWS();
    if (src[i] === ",") i++;
    else if (src[i] === "}") return null;
  }
  return null;
}

// Replicates Binols Go ComputeContributionContentHash + ComputePoWDigest + Ed25519 verify.
export async function verifyContributionPayload(rawText, payload, nowSec, powDifficulty) {
  const pubBytes = hexToBytes((payload.node_pubkey_hex || "").trim());
  if (!pubBytes || pubBytes.length !== 32) {
    return { ok: false, error: "hub: invalid node_pubkey_hex (32 bytes required)" };
  }
  const sigBytes = hexToBytes((payload.signature_hex || "").trim());
  if (!sigBytes || sigBytes.length !== 64) {
    return { ok: false, error: "hub: invalid signature_hex (64 bytes required)" };
  }

  // 1. Verify anonymous node_id == "node-" + hex(sha256(pub)[:12])
  const pubHash = new Uint8Array(await crypto.subtle.digest("SHA-256", pubBytes));
  const expectedNodeID = "node-" + bytesToHex(pubHash.slice(0, 12));
  const nodeID = String(payload.node_id || "").trim();
  if (nodeID !== expectedNodeID) {
    return { ok: false, error: "hub: node_id does not match Ed25519 public key" };
  }

  // 2. Freshness window (±15 min)
  const ts = Number(payload.timestamp_unix || 0);
  if (!Number.isFinite(ts) || Math.abs(nowSec - ts) > MAX_CLOCK_SKEW_SEC) {
    return { ok: false, error: "hub: timestamp outside freshness window (±15 min)" };
  }

  // 3. Require at least one contribution item
  const hasDelta = payload.delta && typeof payload.delta === "object";
  const hasECU = Array.isArray(payload.ecu_proposals) && payload.ecu_proposals.length > 0;
  const hasCS = Array.isArray(payload.checksum_proposals) && payload.checksum_proposals.length > 0;
  const hasTpl = Array.isArray(payload.map_templates) && payload.map_templates.length > 0;
  if (!hasDelta && !hasECU && !hasCS && !hasTpl) {
    return { ok: false, error: "hub: empty contribution payload" };
  }

  // 4. Compute exact content hash (matches compat_contribute.go ComputeContributionContentHash)
  const te = new TextEncoder();
  const chunks = [
    te.encode("BINOLS-CONTRIB-V1\x00"),
    te.encode(nodeID),
    new Uint8Array([0]),
    u64LE(payload.base_version || 0),
    u64LE(ts),
  ];

  if (hasDelta) {
    chunks.push(u16LE(payload.delta.schema_version || 0));
    chunks.push(u64LE(payload.delta.rank || 0));
    const layers = payload.delta.layers || {};
    for (const k of CANONICAL_LORA_LAYERS) {
      chunks.push(te.encode(k));
      const arr = Array.isArray(layers[k]) ? layers[k] : [];
      chunks.push(u64LE(arr.length));
    }
  }
  if (hasECU) {
    const raw = extractTopLevelRawJSON(rawText, "ecu_proposals");
    chunks.push(te.encode(raw || JSON.stringify(payload.ecu_proposals)));
  }
  if (hasCS) {
    const raw = extractTopLevelRawJSON(rawText, "checksum_proposals");
    chunks.push(te.encode(raw || JSON.stringify(payload.checksum_proposals)));
  }
  if (hasTpl) {
    const raw = extractTopLevelRawJSON(rawText, "map_templates");
    chunks.push(te.encode(raw || JSON.stringify(payload.map_templates)));
  }

  const contentHash = new Uint8Array(await crypto.subtle.digest("SHA-256", concatBytes(chunks)));

  // 5. Compute PoW digest = sha256(contentHash || u64LE(pow_nonce))
  const powInput = concatBytes([contentHash, u64LE(payload.pow_nonce || 0)]);
  const powDigest = new Uint8Array(await crypto.subtle.digest("SHA-256", powInput));
  if (powDifficulty > 0 && leadingZeroBits(powDigest) < powDifficulty) {
    return { ok: false, error: `hub: insufficient PoW (< ${powDifficulty} leading zero bits)` };
  }

  // 6. Verify Ed25519 signature over powDigest (32 bytes)
  let cryptoKey;
  try {
    cryptoKey = await crypto.subtle.importKey("raw", pubBytes, { name: "Ed25519" }, false, ["verify"]);
  } catch (e) {
    return { ok: false, error: "hub: invalid Ed25519 key material" };
  }
  const sigValid = await crypto.subtle.verify("Ed25519", cryptoKey, sigBytes, powDigest);
  if (!sigValid) {
    return { ok: false, error: "hub: invalid Ed25519 signature" };
  }

  const acceptedCount =
    (hasDelta ? 1 : 0) +
    (hasECU ? payload.ecu_proposals.length : 0) +
    (hasCS ? payload.checksum_proposals.length : 0) +
    (hasTpl ? payload.map_templates.length : 0);

  return { ok: true, nodeID, acceptedCount };
}

function jsonResp(obj, status = 200, extraHeaders = {}) {
  return new Response(JSON.stringify(obj), {
    status,
    headers: {
      "content-type": "application/json; charset=utf-8",
      "x-content-type-options": "nosniff",
      ...extraHeaders,
    },
  });
}

function isAuthorizedAdmin(request, env) {
  const token = (env.ADMIN_TOKEN || "").trim();
  if (!token || token.length < 16) return false;
  const auth = request.headers.get("authorization") || "";
  if (!auth.startsWith("Bearer ")) return false;
  return timingSafeEqualStr(auth.slice(7).trim(), token);
}

export default {
  async fetch(request, env) {
    const url = new URL(request.url);
    const path = url.pathname;

    // 1. Public health check
    if (path === "/health" || path === "/") {
      if (request.method !== "GET" && request.method !== "HEAD") {
        return jsonResp({ error: "method not allowed" }, 405);
      }
      return jsonResp({
        status: "ok",
        service: "binols-hub-cf-inbox",
        version: "7.2.2",
        active_version: Number(env.ACTIVE_PACK_VERSION || 3),
        require_pow: true,
        pow_difficulty: Number(env.POW_DIFFICULTY || DEFAULT_POW_DIFFICULTY),
        latest_pack_url: env.LATEST_PACK_URL || LATEST_PACK_URL,
      });
    }

    // 2. Signed pack redirect to GitHub Releases CDN (0 EUR/month)
    if (path === "/v1/packs/latest.bpack") {
      if (request.method !== "GET" && request.method !== "HEAD") {
        return jsonResp({ error: "method not allowed" }, 405);
      }
      return Response.redirect(env.LATEST_PACK_URL || LATEST_PACK_URL, 302);
    }

    // 3. Federated contribution inbox (POST /v1/contribute)
    if (path === "/v1/contribute") {
      if (request.method !== "POST") {
        return jsonResp({ error: "method not allowed" }, 405);
      }
      const nowMs = Date.now();
      const ip = request.headers.get("cf-connecting-ip") || "unknown";
      if (!checkRateLimit(ipHits, ip, IP_MAX_PER_MIN, IP_WINDOW_MS, nowMs)) {
        return jsonResp({ error: "rate limit exceeded" }, 429);
      }

      const contentLen = Number(request.headers.get("content-length") || 0);
      if (contentLen > MAX_PAYLOAD_BYTES) {
        return jsonResp({ error: "payload too large (>512 KiB)" }, 413);
      }

      const rawBuf = await request.arrayBuffer();
      if (rawBuf.byteLength === 0 || rawBuf.byteLength > MAX_PAYLOAD_BYTES) {
        return jsonResp({ error: "invalid payload size" }, rawBuf.byteLength > MAX_PAYLOAD_BYTES ? 413 : 400);
      }

      const rawText = new TextDecoder().decode(rawBuf);
      let payload;
      try {
        payload = JSON.parse(rawText);
      } catch {
        return jsonResp({ error: "invalid json" }, 400);
      }
      if (!payload || typeof payload !== "object") {
        return jsonResp({ error: "invalid json object" }, 400);
      }

      const powDiff = Number(env.POW_DIFFICULTY || DEFAULT_POW_DIFFICULTY);
      const res = await verifyContributionPayload(rawText, payload, Math.floor(nowMs / 1000), powDiff);
      if (!res.ok) {
        return jsonResp({ error: res.error }, 400);
      }

      if (!checkRateLimit(nodeHits, res.nodeID, NODE_MAX_PER_MIN, NODE_WINDOW_MS, nowMs)) {
        return jsonResp({ error: "node rate limit exceeded" }, 429);
      }

      // Persist verified contribution to Cloudflare KV (zero personal data, 60-day TTL)
      const randBytes = new Uint8Array(6);
      crypto.getRandomValues(randBytes);
      const key = `contrib:${Math.floor(nowMs / 1000)}:${res.nodeID}:${bytesToHex(randBytes)}`;
      if (!env.INBOX) {
        return jsonResp({ error: "inbox storage not bound" }, 503);
      }
      await env.INBOX.put(key, rawText, {
        expirationTtl: KV_TTL_SECONDS,
        metadata: {
          node_id: res.nodeID,
          base_version: Number(payload.base_version || 0),
          items: res.acceptedCount,
          received_unix: Math.floor(nowMs / 1000),
        },
      });

      return jsonResp(
        {
          accepted: res.acceptedCount,
          effective_quorum: 2,
          node_id: res.nodeID,
        },
        202
      );
    }

    // 4. Admin endpoints (offline PC pull & prune, Bearer ADMIN_TOKEN required)
    if (path === "/v1/admin/inbox") {
      if (!isAuthorizedAdmin(request, env)) {
        return jsonResp({ error: "unauthorized" }, 401);
      }
      if (!env.INBOX) {
        return jsonResp({ error: "inbox storage not bound" }, 503);
      }

      if (request.method === "GET") {
        const limit = Math.min(Math.max(Number(url.searchParams.get("limit") || 50), 1), 100);
        const cursor = url.searchParams.get("cursor") || undefined;
        const includeBody = url.searchParams.get("body") === "1";
        const listed = await env.INBOX.list({ prefix: "contrib:", limit, cursor });
        const items = [];
        for (const k of listed.keys) {
          if (includeBody) {
            const raw = await env.INBOX.get(k.name);
            items.push({ key: k.name, metadata: k.metadata || null, payload_raw: raw });
          } else {
            items.push({ key: k.name, metadata: k.metadata || null });
          }
        }
        return jsonResp({
          count: items.length,
          list_complete: listed.list_complete,
          cursor: listed.cursor || null,
          items,
        });
      }

      if (request.method === "DELETE") {
        let body;
        try {
          body = await request.json();
        } catch {
          return jsonResp({ error: "invalid json" }, 400);
        }
        const keys = Array.isArray(body?.keys) ? body.keys : [];
        let deleted = 0;
        for (const k of keys) {
          if (typeof k === "string" && k.startsWith("contrib:")) {
            await env.INBOX.delete(k);
            deleted++;
          }
        }
        return jsonResp({ deleted });
      }
      return jsonResp({ error: "method not allowed" }, 405);
    }

    return jsonResp({ error: "not found" }, 404);
  },
};
