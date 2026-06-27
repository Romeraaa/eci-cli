#!/usr/bin/env node
// postinstall: download the matching eci binary from GitHub releases into ./bin.
"use strict";

const fs = require("fs");
const path = require("path");
const https = require("https");
const { execFileSync } = require("child_process");
const zlib = require("zlib");

const REPO = "Romeraaa/eci-cli";
const VERSION = "v" + require("./package.json").version;

function target() {
  const platform = { linux: "linux", darwin: "darwin", win32: "windows" }[process.platform];
  const arch = { x64: "amd64", arm64: "arm64" }[process.arch];
  if (!platform || !arch) {
    throw new Error(`plataforma no soportada: ${process.platform}/${process.arch}`);
  }
  const ext = platform === "windows" ? "zip" : "tar.gz";
  const bin = platform === "windows" ? "eci.exe" : "eci";
  return { platform, arch, ext, bin };
}

function get(url) {
  return new Promise((resolve, reject) => {
    https.get(url, { headers: { "User-Agent": "eci-cli-npm" } }, (res) => {
      if (res.statusCode >= 300 && res.statusCode < 400 && res.headers.location) {
        return resolve(get(res.headers.location));
      }
      if (res.statusCode !== 200) {
        return reject(new Error(`HTTP ${res.statusCode} para ${url}`));
      }
      const chunks = [];
      res.on("data", (c) => chunks.push(c));
      res.on("end", () => resolve(Buffer.concat(chunks)));
    }).on("error", reject);
  });
}

async function main() {
  const { platform, arch, ext, bin } = target();
  const asset = `eci_${VERSION.slice(1)}_${platform}_${arch}.${ext}`;
  const url = `https://github.com/${REPO}/releases/download/${VERSION}/${asset}`;
  const binDir = path.join(__dirname, "bin");
  fs.mkdirSync(binDir, { recursive: true });

  console.error(`eci-cli: descargando ${url}`);
  const data = await get(url);
  const archive = path.join(binDir, asset);
  fs.writeFileSync(archive, data);

  if (ext === "zip") {
    // Defer to the platform unzip; on Windows, use tar (bundled in modern Windows).
    execFileSync("tar", ["-xf", archive, "-C", binDir], { stdio: "inherit" });
  } else {
    const tar = zlib.gunzipSync(data);
    const tmp = path.join(binDir, "archive.tar");
    fs.writeFileSync(tmp, tar);
    execFileSync("tar", ["-xf", tmp, "-C", binDir], { stdio: "inherit" });
    fs.unlinkSync(tmp);
  }
  const binPath = path.join(binDir, bin);
  if (process.platform !== "win32") fs.chmodSync(binPath, 0o755);
  fs.unlinkSync(archive);
  console.error(`eci-cli: instalado en ${binPath}`);
}

main().catch((e) => {
  console.error("eci-cli: fallo en la instalación:", e.message);
  process.exit(1);
});
