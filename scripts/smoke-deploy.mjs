// Run only against an isolated deployment created with deploy/compose.smoke.yml.
import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { randomBytes } from "node:crypto";

const consoleURL = process.env.SMOKE_CONSOLE_URL || "http://127.0.0.1:8080";
const imageURL = process.env.SMOKE_IMAGE_URL || consoleURL;
const composeArgs = [
  "compose",
  "--env-file",
  process.env.DEPLOY_ENV_FILE || ".env.deploy",
  "-f",
  "docker-compose.deploy.yml",
];
const logs = execFileSync(
  "docker",
  [...composeArgs, "logs", "--no-color", "app"],
  { encoding: "utf8" },
);
const password = logs.match(/初始管理员密码: (\S+)/)?.[1];
assert.ok(
  password,
  "An isolated first boot must generate an administrator password",
);
let token = "";
async function api(path, method = "GET", data) {
  const response = await fetch(`${consoleURL}/v1${path}`, {
    method,
    headers: {
      "Content-Type": "application/json",
      ...(token && { Authorization: `Bearer ${token}` }),
    },
    body: data === undefined ? undefined : JSON.stringify(data),
  });
  assert.equal(
    response.status,
    200,
    `Management request failed: ${method} ${path}`,
  );
  const envelope = await response.json();
  assert.equal(envelope.code, 0);
  return envelope.data;
}
token = (await api("/auth/login", "POST", { account: "admin", password }))
  .token;
const initial = await api("/management/catalog");
let revision = initial.revision;
const name = `smoke-${randomBytes(4).toString("hex")}`;
async function write(path, method, data = {}) {
  const catalog = await api(`/management${path}`, method, {
    ...data,
    revision,
  });
  revision = catalog.revision;
  return catalog;
}
for (const path of [
  "/console/",
  "/console/styles/new",
  `/console/styles/${name}`,
  "/console/settings",
  "/console/sources",
]) {
  const page = await fetch(`${consoleURL}${path}`);
  assert.equal(page.status, 200);
  const html = await page.text();
  assert.match(html, /id="root"/);
  const asset = html.match(/src="([^"]+\.js)"/)?.[1];
  assert.ok(asset, "Console must contain compiled JavaScript");
  assert.equal((await fetch(new URL(asset, consoleURL))).status, 200);
}
assert.equal((await fetch(`${consoleURL}/v1/management/catalog`)).status, 401);
assert.equal(
  (await fetch(`${consoleURL}/console/assets/missing.js`)).status,
  404,
);
assert.equal((await fetch(`${imageURL}/_source/invalid/token`)).status, 403);
await write("/sources", "POST", {
  name,
  source_url: "http://origin/",
  enabled: true,
});
await write("/settings", "PUT", {
  default_source: initial.default_source,
  fetch_allowed_sources: ["http://origin/"],
});
const parameters = {
  width: 120,
  height: 90,
  fit: "contain",
  quality: 85,
  format: "png",
  filters: [{ name: "round_corner", args: ["12"] }],
};
await write("/styles", "POST", { name, source: name, parameters });
await write(`/styles/${name}/publish`, "POST");
async function png(path, base = imageURL) {
  const response = await fetch(`${base}${path}`);
  assert.equal(response.status, 200, `Image request failed: ${path}`);
  assert.match(response.headers.get("content-type"), /^image\/png/);
  const bytes = Buffer.from(await response.arrayBuffer());
  assert.equal(bytes.subarray(0, 8).toString("hex"), "89504e470d0a1a0a");
  assert.equal(bytes.readUInt32BE(16), 120);
  assert.equal(bytes.readUInt32BE(20), 90);
}
await png(`/sample.svg?style=${name}`);
await png(
  `/fetch/${name}?${new URLSearchParams({ url: "http://origin/sample.svg" })}`,
);
// Metadata previews must traverse the same signed relay and real image processor.
await write(`/styles/${name}`, "PUT", {
  source: name,
  parameters: {
    ...parameters,
    output: "meta",
    filters: [{ name: "avgcolor", args: [] }],
  },
});
const preview = await fetch(`${consoleURL}/v1/management/preview`, {
  method: "POST",
  headers: {
    Authorization: `Bearer ${token}`,
    "Content-Type": "application/json",
  },
  body: JSON.stringify({
    style: name,
    version: "draft",
    image_path: "sample.svg",
  }),
});
assert.equal(preview.status, 200);
assert.match(preview.headers.get("content-type"), /^application\/json/);
assert.ok((await preview.json()).width > 0);
execFileSync("docker", [...composeArgs, "restart", "app"], { stdio: "pipe" });
let ready = false;
for (let attempt = 0; attempt < 60; attempt++) {
  try {
    ready = (await fetch(`${consoleURL}/ready`)).ok;
  } catch {
    /* startup */
  }
  if (ready) break;
  await new Promise((resolve) => setTimeout(resolve, 1000));
}
assert.ok(ready, "Deployment must recover after restart");
token = (await api("/auth/login", "POST", { account: "admin", password }))
  .token;
const restarted = await api("/management/catalog");
assert.equal(restarted.styles[name].versions.length, 1);
assert.equal(restarted.styles[name].draft.output, "meta");
await png(`/sample.svg?style=${name}`);
console.log(
  "PASS: deployed console assets and SPA routes, protected API, private relay, real imagor PNG conversion, path/fetch URLs, JSON preview, administrator and catalog persistence after restart",
);
