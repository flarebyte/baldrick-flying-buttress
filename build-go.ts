#!/usr/bin/env bun

// Builds version-stamped release binaries and writes their checksums.

import crypto from 'node:crypto';
import { promises as fs } from 'node:fs';
import path from 'node:path';

async function ensureDir(p: string): Promise<void> {
  await fs.mkdir(p, { recursive: true });
}

function ensureGoEnv(baseEnv: Record<string, string>, cwd: string) {
  if (!baseEnv.GOCACHE) {
    baseEnv.GOCACHE = path.join(cwd, '.gocache');
  }
  if (!baseEnv.GOMODCACHE) {
    baseEnv.GOMODCACHE = path.join(cwd, '.gomodcache');
  }
}

export async function readReleaseVersion(): Promise<string> {
  const config = await fs.readFile('.gh-flarebyte.cue', 'utf8');
  const release = config.match(/^release\s*:\s*\{([^}]*)\}/m)?.[1] ?? '';
  const fields = [
    ...release.matchAll(
      /(?:^|,)[ \t]*(version|versionSource)[ \t]*:[ \t]*"([^"\r\n]*)"/gm,
    ),
  ];
  if (fields.length !== 1 || !fields[0][2]) {
    throw new Error(
      'Set exactly one of release.version or release.versionSource in .gh-flarebyte.cue',
    );
  }

  const [, field, value] = fields[0];
  let version = value;
  if (field === 'versionSource') {
    const source = await fs.readFile(value, 'utf8');
    version =
      source.match(/^\s*version\s*:\s*["']?([^\s"'#]+)["']?\s*(?:#.*)?$/m)?.[1] ?? '';
  }
  if (!/^[0-9]+\.[0-9]+\.[0-9]+(?:-[0-9A-Za-z.-]+)?(?:\+[0-9A-Za-z.-]+)?$/.test(version)) {
    const setting = field === 'version' ? 'release.version' : value;
    throw new Error(`Expected a semantic version in ${setting}`);
  }
  return version;
}

async function runChecked(
  cmd: string[],
  opts: { cwd?: string; env?: Record<string, string | undefined> } = {},
) {
  const proc = Bun.spawn(cmd, {
    cwd: opts.cwd,
    env: opts.env,
    stdout: 'inherit',
    stderr: 'inherit',
  });
  const exitCode = await proc.exited;
  if (exitCode !== 0) {
    throw new Error(`Command failed (${exitCode}): ${cmd.join(' ')}`);
  }
}

async function runCapture(
  cmd: string[],
  opts: { cwd?: string; env?: Record<string, string | undefined> } = {},
): Promise<string> {
  const proc = Bun.spawn(cmd, {
    cwd: opts.cwd,
    env: opts.env,
    stdout: 'pipe',
    stderr: 'pipe',
  });
  const exitCode = await proc.exited;
  if (exitCode !== 0) {
    return '';
  }
  return (await new Response(proc.stdout).text()).trim();
}

async function sha256File(filePath: string): Promise<string> {
  const hash = crypto.createHash('sha256');
  const file = Bun.file(filePath);
  const stream = file.stream();
  const reader = stream.getReader();
  while (true) {
    const { value, done } = await reader.read();
    if (done) break;
    if (value) hash.update(value);
  }
  return hash.digest('hex');
}

export async function buildReleaseArtifacts(version: string, outputDir = 'build') {
  if (!version)
    throw new Error('A release version is required');

  const currentDirectory = process.cwd();
  const artifactName = 'baldrick-flying-buttress';
  const modulePath =
    (await runCapture(['go', 'list', '-m'], { cwd: currentDirectory })) ||
    `github.com/flarebyte/${artifactName}`;
  const commitFromGit = await runCapture(
    ['git', 'rev-parse', '--short=12', 'HEAD'],
    { cwd: currentDirectory },
  );
  const commit = process.env.COMMIT || commitFromGit || 'unknown';
  const currentDate =
    process.env.DATE ?? new Date().toISOString().replace(/\.\d{3}Z$/, 'Z');
  const ldflags = [
    `-X ${modulePath}/internal/buildinfo.Version=${version}`,
    `-X ${modulePath}/internal/buildinfo.Commit=${commit}`,
    `-X ${modulePath}/internal/buildinfo.Date=${currentDate}`,
  ].join(' ');

  const platforms = [
    { label: 'Linux (amd64)', os: 'linux', arch: 'amd64' },
    { label: 'Linux (arm64)', os: 'linux', arch: 'arm64' },
    { label: 'macOS (Apple Silicon)', os: 'darwin', arch: 'arm64' },
  ] as const;

  await ensureDir(outputDir);
  await ensureDir(path.join(currentDirectory, '.gocache'));
  await ensureDir(path.join(currentDirectory, '.gomodcache'));

  const builtFiles: string[] = [];

  for (const p of platforms) {
    console.log(p.label);
    const env: Record<string, string> = { ...process.env } as Record<
      string,
      string
    >;
    ensureGoEnv(env, currentDirectory);
    env.GOOS = p.os;
    env.GOARCH = p.arch;
    if (p.os === 'darwin') {
      const macArch = p.arch === 'amd64' ? 'x86_64' : 'arm64';
      env.CGO_ENABLED = '1';
      env.CC = 'clang';
      env.CGO_CFLAGS = `-arch ${macArch}`;
      env.CGO_LDFLAGS = `-arch ${macArch}`;
      env.MACOSX_DEPLOYMENT_TARGET = env.MACOSX_DEPLOYMENT_TARGET || '11.0';
    }

    const out = path.join(outputDir, `${artifactName}-${p.os}-${p.arch}`);
    await runChecked(
      ['go', 'build', '-o', out, '-ldflags', ldflags, './cmd/flyb'],
      {
        env,
      },
    );
    builtFiles.push(out);
  }

  // checksums (sha256), format: "<hex>  <path>" like shasum
  const lines: string[] = [];
  for (const f of builtFiles) {
    const digest = await sha256File(f);
    lines.push(`${digest}  ${path.basename(f)}`);
  }
  const checksums = path.join(outputDir, 'checksums.txt');
  await fs.writeFile(checksums, `${lines.join('\n')}\n`, 'utf8');
  return [...builtFiles, checksums];
}

if (import.meta.main) {
  try {
    await buildReleaseArtifacts(await readReleaseVersion());
  } catch (error) {
    console.error(error);
    process.exitCode = 1;
  }
}
