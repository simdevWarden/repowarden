#!/usr/bin/env node
// Lanceur npm de repowarden (ticket #627) : lance le binaire Go de la plateforme (dist/), qui exécute les commandes
// portées en Go et confie les autres au point d'entrée bash. Sans binaire pour cette plateforme (ou dans un clone
// sans dist/), le point d'entrée bash est lancé directement : l'usage ne change jamais.
"use strict";
const { spawnSync } = require("node:child_process");
const fs = require("node:fs");
const path = require("node:path");

const root = path.dirname(__dirname);
const os = { darwin: "darwin", linux: "linux", win32: "windows" }[process.platform];
const arch = { x64: "amd64", arm64: "arm64" }[process.arch];
const exe = os && arch && path.join(root, "dist", `repowarden-${os}-${arch}${os === "windows" ? ".exe" : ""}`);

const [cmd, args] =
  exe && fs.existsSync(exe)
    ? [exe, process.argv.slice(2)]
    : ["bash", [path.join(root, "bin", "repowarden"), ...process.argv.slice(2)]];
const r = spawnSync(cmd, args, { stdio: "inherit", env: { ...process.env, REPOWARDEN_ROOT: root } });
if (r.error) {
  console.error(`✖ ${cmd} : ${r.error.message}`);
  process.exit(1);
}
if (r.signal) process.kill(process.pid, r.signal);
process.exit(r.status === null ? 1 : r.status);
