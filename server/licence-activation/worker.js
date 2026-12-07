// Scritto's licence activation server, a Cloudflare Worker. Creem sells Scritto
// and emails the buyer a licence key. The app sends that key here once; this
// activates it on Creem for the buyer's computer (with the Creem API key, which
// can't ship in the app) and answers with a licence code, which the app then
// checks offline. The code is the key and an Ed25519 signature of it.
//
// Secrets: CREEM_API_KEY, LICENCE_SIGNING_KEY and LICENCE_PUBLIC_KEY (from
// `cargo run --example licence_codes -- new-key`). CREEM_API_ADDRESS is
// https://test-api.creem.io while trying it in Creem's test mode.

export default {
  async fetch(request, env) {
    if (request.method !== "POST") return answer(405, "Send the licence key with POST.");
    const { key, instance_name: computerName } = await request.json().catch(() => ({}));
    if (typeof key !== "string" || !key.trim()) return answer(400, "Type the licence key from your email.");

    const creem = await fetch(`${env.CREEM_API_ADDRESS ?? "https://api.creem.io"}/v1/licenses/activate`, {
      method: "POST",
      headers: { "x-api-key": env.CREEM_API_KEY, "Content-Type": "application/json", accept: "application/json" },
      body: JSON.stringify({ key: key.trim(), instance_name: computerName || "A computer" }),
    });
    if (creem.status === 404) return answer(404, "This licence key isn't right. Please copy it again from your email.");
    if (creem.status === 403) return answer(403, "This licence key is already used on as many computers as it allows.");
    if (!creem.ok) return answer(502, "The licence couldn't be checked just now. Please try again later.");
    const licence = await creem.json();
    if (licence.status !== "active") return answer(403, "This licence key is no longer active.");

    return Response.json({ code: await licenceCode(key.trim(), env) });
  },
};

function answer(status, message) {
  return Response.json({ message }, { status });
}

/** "<text in base64url>.<signature in base64url>", as the app checks it. */
async function licenceCode(text, env) {
  const signingKey = await crypto.subtle.importKey(
    "jwk",
    { kty: "OKP", crv: "Ed25519", d: env.LICENCE_SIGNING_KEY, x: env.LICENCE_PUBLIC_KEY },
    { name: "Ed25519" },
    false,
    ["sign"],
  );
  const textBytes = new TextEncoder().encode(text);
  const signature = await crypto.subtle.sign("Ed25519", signingKey, textBytes);
  return `${base64Url(textBytes)}.${base64Url(new Uint8Array(signature))}`;
}

function base64Url(bytes) {
  return btoa(String.fromCharCode(...bytes)).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
}
