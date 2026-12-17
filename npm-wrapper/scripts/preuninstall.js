#!/usr/bin/env node
/**
 * Pre-uninstall cleanup for @sarathirajanhere/ezhilan.
 */
const path = require('path');
const fs = require('fs');

const targetDir = path.resolve(__dirname, '..');
const binDir = path.join(targetDir, 'bin');

try {
  fs.rmSync(path.join(binDir, 'ezhilan'), { force: true });
  console.log('ezhilan binary removed.');
} catch (err) {
  // ignore
}
