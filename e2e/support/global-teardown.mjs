import fs from 'node:fs/promises';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { stopProcess } from './processes.mjs';

const here = path.dirname(fileURLToPath(import.meta.url));
const e2eRoot = path.resolve(here, '..');
const runtimePath = path.join(e2eRoot, '.runtime.json');

export default async function globalTeardown() {
  let runtime;
  try { runtime = JSON.parse(await fs.readFile(runtimePath, 'utf8')); } catch { return; }
  for (const pid of [
    runtime.appPid, runtime.devPid, runtime.staticPid, runtime.apiPid,
    runtime.manualPid, runtime.manualStaticPid, runtime.selfPid, runtime.selfPrefixPid,
  ]) {
    stopProcess(pid);
  }
  await fs.rm(runtime.target, { recursive: true, force: true });
  await fs.rm(runtimePath, { force: true });
}
