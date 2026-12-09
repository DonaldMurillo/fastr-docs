import { execFileSync } from 'node:child_process';

export function stopProcess(pid) {
  if (!Number.isSafeInteger(pid) || pid < 1) return;
  try {
    if (process.platform === 'win32') {
      execFileSync('taskkill', ['/PID', String(pid), '/T', '/F'], { stdio: 'ignore', windowsHide: true });
    } else {
      // The dev command launches child processes through Go. Stop the group
      // so a watcher cannot keep serving the port after the test run.
      process.kill(-pid, 'SIGTERM');
    }
  } catch {}
}
