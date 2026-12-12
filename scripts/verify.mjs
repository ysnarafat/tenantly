import { spawnSync } from 'node:child_process';
import { fileURLToPath } from 'node:url';
import path from 'node:path';

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const requested = process.argv.slice(2);
const groups = requested.length ? requested : ['all'];
const available = ['frontend', 'api', 'notification', 'all'];
if (groups.some((group) => !available.includes(group))) {
  console.error(`Usage: node scripts/verify.mjs [${available.join('|')}] ...`);
  process.exit(2);
}

const selected = (name) => groups.includes('all') || groups.includes(name);
const run = (directory, command, args) => {
  console.log(`\n> ${directory}: ${command} ${args.join(' ')}`);
  const executable = process.platform === 'win32' && command === 'npm' ? 'npm.cmd' : command;
  const result = spawnSync(executable, args, {
    cwd: path.join(root, directory),
    stdio: 'inherit',
    shell: process.platform === 'win32' && command === 'npm',
  });
  if (result.error || result.status !== 0) {
    if (result.error) console.error(result.error.message);
    process.exit(result.status || 1);
  }
};

if (selected('api')) {
  const formatting = spawnSync('gofmt', ['-s', '-l', '.'], {
    cwd: path.join(root, 'src/backend/api'),
    encoding: 'utf8',
  });
  if (formatting.error || formatting.status !== 0 || formatting.stdout.trim()) {
    console.error(formatting.error?.message || formatting.stderr || `Unformatted Go files:\n${formatting.stdout}`);
    process.exit(1);
  }
  run('src/backend/api', 'go', ['vet', './...']);
  run('src/backend/api', 'go', ['test', './internal/...']);
  run('src/backend/api', 'go', ['build', './...']);
}
if (selected('frontend')) {
  for (const script of ['format:check', 'lint', 'lint:operations', 'build', 'build:operations']) {
    run('src/frontend', 'npm', ['run', script]);
  }
  for (const script of ['test', 'test:operations']) {
    run('src/frontend', 'npm', ['run', script, '--', '--watch=false', '--browsers=ChromeHeadless']);
  }
}
if (selected('notification')) {
  run('src/backend/notification-service', 'dotnet', ['build', '--warnaserror']);
}
