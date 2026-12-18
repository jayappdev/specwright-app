// duckdb_data_query: what the sql may not do, and which files it may use.
//   node --test library/tools/duckdb_data_query/test/
"use strict";
const test = require("node:test");
const assert = require("node:assert");
const os = require("node:os");
const path = require("node:path");
const { checkSQL, localOK } = require("../index.js");

test("statements that write files, run code or lift the limits are refused", () => {
  for (const s of [
    "COPY (SELECT 1) TO '/tmp/a.bat'",
    "select 1; attach 'x.db' as z",
    "INSTALL shellfs; LOAD shellfs",
    "SET enable_external_access = true",
    "PRAGMA enable_profiling",
    "CREATE SECRET s (TYPE s3)",
    "EXPORT DATABASE '/tmp/x'",
  ]) {
    assert.notStrictEqual(checkSQL(s), "", s);
  }
});

test("queries pass, and words inside strings or comments do not count", () => {
  for (const s of [
    "SELECT * FROM orders",
    "WITH a AS (SELECT 1) SELECT * FROM a",
    "CREATE TEMP TABLE t AS SELECT 1; SELECT * FROM t",
    "SELECT 'copy this; attach that' AS note -- set x\nFROM orders",
    "FROM orders LIMIT 5",
  ]) {
    assert.strictEqual(checkSQL(s), "", s);
  }
});

test("local files must be in the project or the temporary folder", () => {
  const roots = [os.tmpdir()];
  assert.ok(localOK(path.join(os.tmpdir(), "x.csv"), roots));
  assert.ok(!localOK("/etc/passwd", roots));
  assert.ok(!localOK(path.join(os.tmpdir(), "..", "etc", "passwd"), roots));
});
