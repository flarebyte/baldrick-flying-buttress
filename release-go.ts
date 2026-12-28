#!/usr/bin/env bun

import { mkdtemp, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { buildReleaseArtifacts, readVersionFromProjectYAML } from './build-go';

async function runChecked(cmd: string[]) {
  const proc = Bun.spawn(cmd, { stdout: 'inherit', stderr: 'inherit' });
  const code = await proc.exited;
  if (code !== 0) throw new Error(`Command failed (${code}): ${cmd.join(' ')}`);
}

async function main() {
  const args = process.argv.slice(2);
  const dryRun = args.length === 1 && args[0] === '--dry-run';
  if (args.length > 0 && !dryRun) {
    throw new Error('Usage: bun run release-go.ts [--dry-run]');
  }

  const version = (await readVersionFromProjectYAML()).trim();
  if (!version) {
    throw new Error('version not found in main.project.yaml (tags.version)');
  }
  const tag = `v${version}`;
  if (dryRun) {
    console.log(
      `Would verify ${tag}, run release checks, build once, and publish the resulting artifacts.`,
    );
    return;
  }

  await runChecked(['gh', 'flarebyte', 'version']);
  await runChecked(['gh', 'flarebyte', 'lint']);
  await runChecked(['gh', 'flarebyte', 'test']);
  await runChecked(['make', 'release-check']);
  await runChecked(['gh', 'flarebyte', 'e2e']);

  const outputDir = await mkdtemp(join(tmpdir(), 'flyb-release-'));
  try {
    const artifacts = await buildReleaseArtifacts(version, outputDir);
    await runChecked([
      'gh',
      'release',
      'create',
      tag,
      ...artifacts,
      '--generate-notes',
      '--repo',
      'flarebyte/baldrick-flying-buttress',
    ]);
  } finally {
    await rm(outputDir, { recursive: true, force: true });
  }
}

main().catch((error: unknown) => {
  console.error(error);
  process.exitCode = 1;
});
