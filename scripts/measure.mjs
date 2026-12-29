// Run a real verification and emit only measurements, never logs or prompts.
import { spawnSync } from 'node:child_process';
import { statSync } from 'node:fs';
import { join } from 'node:path';
const args = process.argv.slice(2);
const start = performance.now();
const p = spawnSync(process.env.APPS_FACTORY || 'apps-factory', ['verify', ...args, '--json'], {encoding:'utf8',maxBuffer:32*1024*1024});
if (p.error) throw p.error;
const data = JSON.parse(p.stdout);
const checks = [data].flat().map(r => {
  const size = file => {
    try {return statSync(join(r.artifacts,file)).size;} catch {return null;}
  };
  return {app:r.app,platform:r.platform,tests:r.tests,success:r.success,raw_bytes:size('raw.log'),report_bytes:size('report.json'),raw_lines:r.parsed?.raw_lines,failed_tests:r.parsed?.failed_test_count};
});
console.log(JSON.stringify({elapsed_ms:Math.round(performance.now()-start),exit:p.status,stdout_bytes:Buffer.byteLength(p.stdout),checks}));
process.exitCode=p.status ?? 1;
