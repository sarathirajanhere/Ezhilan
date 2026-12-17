#!/usr/bin/env node
/**
 * Post-install script for @sarathirajanhere/ezhilan npm package.
 * Downloads the prebuilt Ezhilan Go binary from GitHub Releases and installs it.
 *
 * File naming follows GoReleaser defaults:
 *   ezhilan_linux_amd64.tar.gz
 *   ezhilan_darwin_amd64.tar.gz
 *   ezhilan_darwin_arm64.tar.gz
 *   ezhilan_windows_amd64.zip
 */
const fs = require('fs');
const path = require('path');
const os = require('os');
const https = require('https');
const { execSync } = require('child_process');

const VERSION = '0.2.2';
const REPO = 'sarathirajanhere/Ezhilan';

// Map Node.js os/arch to GoReleaser (Go) conventions
const osMap = { linux: 'linux', darwin: 'darwin', win32: 'windows' };
const archMap = { x64: 'amd64', arm64: 'arm64', ia32: '386' };

const goOs = osMap[os.platform()] || os.platform();
const goArch = archMap[os.arch()] || os.arch();
const archiveName = `ezhilan_${goOs}_${goArch}${goOs === 'windows' ? '.zip' : '.tar.gz'}`;
const downloadUrl = `https://github.com/${REPO}/releases/download/v${VERSION}/${archiveName}`;

const targetDir = path.resolve(__dirname, '..');
const targetArchive = path.join(targetDir, archiveName);
const finalBin = path.join(targetDir, 'bin', 'ezhilan');

function download(url, dest) {
  return new Promise((resolve, reject) => {
    const req = https.get(url, (resp) => {
      // Follow redirects (GitHub releases use 301/302 to user-provided URLs)
      if (resp.statusCode >= 300 && resp.statusCode < 400 && resp.headers.location) {
        const nextUrl = new URL(resp.headers.location, url).href;
        resp.resume();
        resolve(download(nextUrl, dest));
        return;
      }
      if (resp.statusCode !== 200) {
        resp.resume();
        reject(new Error(`Failed to download: HTTP ${resp.statusCode}`));
        return;
      }
      const file = fs.createWriteStream(dest);
      resp.pipe(file);
      file.on('finish', () => {
        file.close();
        resolve();
      });
      file.on('error', (err) => {
        fs.unlink(dest, () => {});
        reject(err);
      });
    });
    req.on('error', (err) => {
      reject(err);
    });
  });
}

function extractArchive(archivePath, destDir) {
  if (archivePath.endsWith('.zip')) {
    if (os.platform() === 'win32') {
      execSync(`powershell -Command "Expand-Archive -Path '${archivePath}' -DestinationPath '${destDir}' -Force"`, { stdio: 'inherit' });
    } else {
      execSync(`unzip -o '${archivePath}' -d '${destDir}'`, { stdio: 'inherit' });
    }
  } else {
    execSync(`tar -xzf '${archivePath}' -C '${destDir}'`, { stdio: 'inherit' });
  }
}

function findBinary(dir) {
  const entries = fs.readdirSync(dir);
  for (const entry of entries) {
    const full = path.join(dir, entry);
    if (entry === 'ezhilan' || entry === 'ezhilan.exe') {
      return full;
    }
    if (fs.statSync(full).isDirectory()) {
      const found = findBinary(full);
      if (found) return found;
    }
  }
  return null;
}

async function main() {
  console.log(`\n📦 Installing Ezhilan binary for ${goOs}-${goArch}...`);

  try {
    await download(downloadUrl, targetArchive);

    const tmpDir = path.join(targetDir, '.ezhilan-tmp');
    fs.mkdirSync(tmpDir, { recursive: true });
    extractArchive(targetArchive, tmpDir);

    const binPath = findBinary(tmpDir);
    if (!binPath) {
      throw new Error(`Could not find 'ezhilan' binary inside ${archiveName}`);
    }

    fs.copyFileSync(binPath, finalBin);
    fs.chmodSync(finalBin, 0o755);

    // Cleanup
    fs.rmSync(targetArchive, { force: true });
    fs.rmSync(tmpDir, { recursive: true, force: true });

    console.log(`✅ Ezhilan installed at ${finalBin}`);
    console.log('\nNext steps:');
    console.log('  1. ezhilan setup   # configure your API key and preferences');
    console.log('  2. ezhilan run     # start the agent harness');
  } catch (err) {
    // Fallback: use a locally-bundled binary if present
    try {
      const stat = fs.statSync(targetArchive);
      if (stat.isFile() && stat.size > 0) {
        const tmpDir = path.join(targetDir, '.ezhilan-tmp');
        fs.mkdirSync(tmpDir, { recursive: true });
        extractArchive(targetArchive, tmpDir);
        const binPath = findBinary(tmpDir);
        if (binPath) {
          fs.copyFileSync(binPath, finalBin);
          fs.chmodSync(finalBin, 0o755);
          console.log(`\n✅ Ezhilan installed at ${finalBin} (using bundled binary)`);
          console.log('\nNext steps:');
          console.log('  1. ezhilan setup   # configure your API key and preferences');
          console.log('  2. ezhilan run     # start the agent harness');
          return;
        }
      }
    } catch (e) {
      // File doesn't exist or can't be stat'd
    }
    console.error(`\n❌ Failed to download Ezhilan binary: ${err.message}`);
    console.error('\nMake sure a release exists at:');
    console.error(`  https://github.com/${REPO}/releases/tag/v${VERSION}`);
    console.error('\nOr build locally:');
    console.error('  GOOS=linux GOARCH=amd64 go build -o bin/ezhilan_linux_amd64 ./cmd/ezhilan');
    process.exit(1);
  }
}

main();
