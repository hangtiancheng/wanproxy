import assert from "node:assert/strict";
import { readFileSync, readdirSync } from "node:fs";
import { join } from "node:path";
import { test } from "node:test";
import { Ajv2020 } from "ajv/dist/2020.js";

const root = import.meta.dirname;

function readJson(path: string): unknown {
  return JSON.parse(readFileSync(join(root, path), "utf8"));
}

function jsonFiles(directory: string): string[] {
  const paths = readdirSync(join(root, directory))
    .filter((name) => name.endsWith(".json"))
    .sort()
    .map((name) => join(directory, name));
  assert.ok(paths.length, `No JSON files in ${directory}`);
  return paths;
}

// Some conditional subschemas inherit their object type through a $ref.
const ajv = new Ajv2020({ strictTypes: false, allErrors: true });
const schema = readJson("schema.json");
assert.ok(schema && typeof schema === "object" && !Array.isArray(schema));
// Compilation also validates the schema against the Draft 2020-12 meta-schema.
const validate = ajv.compile(schema);

function check(path: string, expected: boolean) {
  test(path, () => {
    const valid = validate(readJson(path));
    assert.equal(
      valid,
      expected,
      expected ? ajv.errorsText(validate.errors) : "Expected rejection",
    );
  });
}

for (const path of [
  ...jsonFiles("../examples"),
  "../wanproxy.example.json",
  "../../server/demo/wanproxy.example.json",
]) {
  check(path, true);
}

for (const kind of ["valid", "invalid"]) {
  for (const path of jsonFiles(`testdata/${kind}`)) {
    check(path, kind === "valid");
  }
}
