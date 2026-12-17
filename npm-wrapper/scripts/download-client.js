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
    const req = https.get(url, (resp) => {
      if (resp.statusCode !== 200) {
        resp.resume(); // consume response data to free memory
        reject(new Error(`Failed to download: HTTP ${resp.statusCode}`));
        return;
      }
      const file = fs.createWriteStream(dest);
      resp.pipe(file);
      file.on('finish', () => {
        file.close();
        fs.chmodSync(dest, 0o755);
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
    // Fallback: use the locally-bundled binary (when installing from npm package
    // without GitHub releases available)
    const fs = require('fs');
    try {
      const stat = fs.statSync(targetBin);
      if (stat.isFile() && stat.size > 0) {
        fs.chmodSync(targetBin, 0o755);
        fs.chmodSync(finalBin, 0o755);
        console.log(`\n✅ Ezhilan installed at ${finalBin} (using bundled binary)`);
        console.log('\nNext steps:');
        console.log('  1. ezhilan setup   # configure your API key and preferences');
        console.log('  2. ezhilan run     # start the agent harness');
        return;
      }
    } catch (e) {
      // File doesn't exist or can't be stat'd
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
