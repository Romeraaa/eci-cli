#!/usr/bin/env node
// Launcher: exec the downloaded eci binary, forwarding args and exit code.
"use strict";

const path = require("path");
const fs = require("fs");
const { spawnSync } = require("child_process");

const bin = process.platform === "win32" ? "eci.exe" : "eci";
const binPath = path.join(__dirname, "bin", bin);

if (!fs.existsSync(binPath)) {
  console.error("eci-cli: binario no encontrado; reinstala el paquete (npm install -g eci-cli).");
  process.exit(1);
}

const res = spawnSync(binPath, process.argv.slice(2), { stdio: "inherit" });
process.exit(res.status === null ? 1 : res.status);
