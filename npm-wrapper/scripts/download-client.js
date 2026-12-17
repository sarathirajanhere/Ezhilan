#!/usr/bin/env node
/**
 * Post-install script for @sarathirajanhere/ezhilan npm package.
 * Downloads the prebuilt Ezhilan Go binary from GitHub Releases and installs it.
 */
const fs = require('fs');
const path = require('path');
const os = require('os');
const https = require('https');
const { execSync } = require('child_process');

const VERSION = '1.0.0';
const REPO = 'sarathirajanhere/Ezhilan';
const BIN_NAME = `ezhilan-${os.platform()}-${os.arch()}`;
const DOWNLOAD_URL = `https://github.com/${REPO}/releases/download/v${VERSION}/${BIN_NAME}`;

const targetDir = path.resolve(__dirname, '..');
const targetBin = path.join(targetDir, 'bin', BIN_NAME);
const finalBin = path.join(targetDir, 'bin', 'ezhilan');

function download(url, dest) {
  return new Promise((resolve, reject) => {
    const file = fs.createWriteStream(dest);
    https.get(url, (resp) => {
      if (resp.statusCode !== 200) {
        reject(new Error(`Failed to download: HTTP ${resp.statusCode}`));
        return;
      }
      resp.pipe(file);
      file.on('finish', () => {
        file.close();
        fs.chmodSync(dest, 0o755);
        resolve();
      });
    }).on('error', (err) => {
      fs.unlink(dest, () => {});
      reject(err);
    });
  });
}

async function main() {
  console.log(`\n📦 Installing Ezhilan binary for ${os.platform()}-${os.arch()}...`);

  try {
    await download(DOWNLOAD_URL, targetBin);
    // Copy to the name npm bin expects
    fs.copyFileSync(targetBin, finalBin);
    fs.chmodSync(finalBin, 0o755);
    console.log(`✅ Ezhilan installed at ${finalBin}`);
    console.log('\nNext steps:');
    console.log('  1. ezhilan setup   # configure your API key and preferences');
    console.log('  2. ezhilan run     # start the agent harness');
  } catch (err) {
    // Fallback: use a locally-built binary if present (development mode)
    const fs = require('fs');
    if (fs.existsSync(targetBin)) {
      fs.chmodSync(targetBin, 0o755);
      fs.copyFileSync(targetBin, finalBin);
      fs.chmodSync(finalBin, 0o755);
      console.log(`\n⚠️  GitHub download failed (${err.message}), using local binary instead.`);
      console.log(`✅ Ezhilan installed at ${finalBin}`);
      console.log('\nNext steps:');
      console.log('  1. ezhilan setup   # configure your API key and preferences');
      console.log('  2. ezhilan run     # start the agent harness');
      return;
    }
    console.error(`\n❌ Failed to download Ezhilan binary: ${err.message}`);
    console.error('\nMake sure a release exists at:');
    console.error(`  https://github.com/${REPO}/releases/tag/v${VERSION}`);
    console.error('\nOr build locally:');
    console.error('  GOOS=linux GOARCH=amd64 go build -o npm-wrapper/bin/ezhilan-linux-x64 ./cmd/ezhilan');
    process.exit(1);
  }
}

main();
