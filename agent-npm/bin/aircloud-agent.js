#!/usr/bin/env node
"use strict";

require("../lib/cli").main().catch((err) => {
  const msg = err && err.message ? err.message : String(err);
  console.error(msg);
  process.exit(1);
});
