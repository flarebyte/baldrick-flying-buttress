# Document schemas and rendering

Proposed JSON Schema validation and annotation-driven rendering for referenced files.

## Document contract

### Audience and scope

#### Validate and present document inputs

Use JSON Schema Draft 2020-12 to validate JSON, YAML, and CSV documents referenced by a Flyb manifest. The manifest selects a schema by filename suffix. A separate Markdown rendering option uses presentation hints from that schema.

A project maintainer can run lint before generating reports or in CI. A report author can use the same schema to specify field labels, column labels, and display order.

### Bindings

#### Map compound suffixes to relative schema paths

Add an optional top-level `schemasByExtension` map to the `*.flyb.cue` manifest. A key is a case-sensitive literal suffix beginning with a dot and ending in `.json`, `.yaml`, `.yml`, or `.csv`. Keys preserve the dot delimiter, so `.todo.json` matches `weekly.todo.json`. If more than one suffix matches, the longest wins. For example, `.todo.json` takes precedence over `.json`.

Each value is a relative path to a JSON Schema file, resolved from the loaded manifest directory. A note path uses the same existing manifest-relative base. Absolute paths, URLs, and paths or symlinks that escape this directory are invalid for schemas and matched document inputs. File reads must honor the existing input-size and cancellation policy.

The manifest first validates the shape and path syntax of the bindings. Lint walks all `notes[].filepath` input references, including notes absent from reports. It skips nonmatching paths, inline Markdown, schema declarations themselves, and `reports[].filepath` output destinations. It opens a schema only when a referenced input selects it. Distinct note references to the same normalized path are checked once. The command walks neither the filesystem nor files linked from the documents.

#### Manifest fragment

```cue
package flyb

// Proposed fields for a consumer's *.flyb.cue.
schemasByExtension: {
    ".todo.json": "schemas/todo.schema.json"
    ".todo.yaml": "schemas/todo.schema.json"
    ".todo.csv":  "schemas/todo-table.schema.json"
}

notes: [
    {name: "todo.weekly", title: "Weekly todo", filepath: "inputs/weekly.todo.json"},
    {name: "todo.inbox", title: "Inbox todo", filepath: "inputs/inbox.todo.yaml"},
    {
        name: "todo.backlog"
        title: "Todo backlog"
        filepath: "inputs/backlog.todo.csv"
        arguments: ["render-document=schema"]
    },
]
```

### Document projection and validation

#### Project each document into a JSON-compatible value

Dispatch by the final extension of the selected document and validate its complete projected value. Follow Corkboard’s internal `docformat.Project` and `projectCSV` design for strict JSON and CSV. Keep the projection internal to Flyb because Go’s `internal` package boundary prevents importing Corkboard’s transformer.

- JSON accepts one UTF-8 value with exact numeric values. Reject duplicate object keys and trailing content.
- YAML accepts one UTF-8, JSON-compatible YAML document. Preserve scalar types and reject duplicate or non-string mapping keys, aliases, merge keys, custom tags, and extra documents. Preserve source locations where the YAML parser provides them.
- CSV projects to an object with `columns` in header order and `rows` in source order. Each row is an object keyed by the headers. Cells remain strings, including empty strings, leading zeros, and quoted whitespace. Reject missing, empty, or duplicate headers, malformed quoting, and rows of the wrong width. Keep header and cell positions for diagnostics. A header-only file projects to an empty `rows` array.

Use `github.com/santhosh-tekuri/jsonschema/v6` to compile and validate schemas. Default to Draft 2020-12 and reject declarations for other drafts in the first release. Allow same-resource fragment references such as `#/$defs/todo`. Reject other references, including relative references to another file and remote references. The compiler must use a loader that cannot fetch resources from disk or the network beyond the explicitly loaded schema. Compile once per distinct resolved schema path per invocation.

### Lint contract

#### Run the lint and generation commands

```bash
# Run from the project root or provide the full manifest path from elsewhere.
flyb lint documents --config ./doc/project.flyb.cue

# Only opted-in notes use the schema's presentation hints.
flyb generate markdown --config ./doc/project.flyb.cue
```

#### Lint referenced documents for CI

Run `flyb lint documents --config PATH`. The command resolves the manifest, checks selected inputs, and returns a JSON `diagnostics` array on stdout using the existing lint envelope. Each document finding includes its manifest-relative `documentPath`, the selected `schemaPath`, and an RFC 6901 `instancePath` for validation failures. The empty pointer identifies the root value. Include 1-based `line` and `column` when the source location is known.

Use `document-schema-binding-invalid` for invalid bindings, `document-input-unavailable` for missing or unreadable documents, `document-schema-unavailable` for missing or unreadable schema files, `document-schema-compile-error` for malformed JSON Schema or unsupported references, `document-parse-error` for projection failures, and `document-schema-violation` for invalid projected values. Continue with independent documents after input errors. Emit one finding for a failed shared schema with `schemaPath` and skip its documents. A schema-level finding can omit `documentPath`. Order diagnostics by document path, schema path, instance pointer, code, and message, using normalized relative paths and lexical sort order.

Exit 0 with an empty diagnostics array when all selected inputs pass, or when no inputs match. Exit 1 for findings that block validation. Use exit 2 and stderr for command or runtime failures that prevent normal lint output, such as cancellation or inability to write the result. Lint reads inputs without rendering reports, creating files, or modifying documents.

## Markdown rendering

### Presentation hints

#### Render with optional schema annotations

Add a root `x-flyb-render` annotation to the JSON Schema. A file-backed note opts in using `arguments: ["render-document=schema"]`. Notes without this argument retain the current rendering. Lint ignores the presentation annotation and still rejects malformed JSON or an invalid JSON Schema during schema compilation. Flyb interprets the annotation separately when generating Markdown for an opted-in note.

Support two presentation modes. `fields` renders ordered labeled values selected by JSON Pointers relative to the projected document. `table` selects an array with `rowsPath` and renders an ordered set of labeled columns using pointers relative to each row. The CSV form uses `/rows`. Omit absent fields in fields mode. Render absent cells as empty table cells. Render scalar values as text and structured values as compact JSON with deterministic object key ordering. Use Markdown escaping for labels and values. Display order follows the declared hints and the projected row order.

An opted-in note with no matching schema or annotation, malformed hints, an invalid projected document, or a table pointer that does not resolve to an array produces a rendering diagnostic. Rendering hints cannot run code, evaluate templates, fetch resources, or change the document projection.

### Typed examples

#### Typed schema, projection, and lint examples

```ts
export type Todo = {
  title: string;
  done: boolean;
};

// A JSON input or a YAML input produces the same value.
export const todo: Todo = { title: 'Write tests', done: false };

// Input text: id,title,done\n001,Write tests,false\n
export type CsvDocument = {
  columns: string[];
  rows: Record<string, string>[];
};
export const csvDocument: CsvDocument = {
  columns: ['id', 'title', 'done'],
  rows: [{ id: '001', title: 'Write tests', done: 'false' }],
};

export type RenderColumn = { path: string; label: string };
export type RenderAnnotation =
  | { mode: 'fields'; fields: RenderColumn[] }
  | { mode: 'table'; rowsPath: string; columns: RenderColumn[] };

export type AnnotatedSchema = {
  $schema: 'https://json-schema.org/draft/2020-12/schema';
  type: 'object';
  properties: Record<string, object>;
  required: string[];
  additionalProperties: boolean;
  'x-flyb-render': RenderAnnotation;
};

export const todoSchema: AnnotatedSchema = {
  $schema: 'https://json-schema.org/draft/2020-12/schema',
  type: 'object',
  properties: { title: { type: 'string', minLength: 1 }, done: { type: 'boolean' } },
  required: ['title', 'done'],
  additionalProperties: false,
  'x-flyb-render': {
    mode: 'fields',
    fields: [
      { path: '/title', label: 'Title' },
      { path: '/done', label: 'Complete' },
    ],
  },
};

export const todoTableSchema: AnnotatedSchema = {
  $schema: 'https://json-schema.org/draft/2020-12/schema',
  type: 'object',
  properties: {
    columns: { const: ['id', 'title', 'done'] },
    rows: {
      type: 'array',
      items: {
        type: 'object',
        properties: {
          id: { type: 'string', pattern: '^[0-9]+$' },
          title: { type: 'string', minLength: 1 },
          done: { enum: ['true', 'false'] },
        },
        required: ['id', 'title', 'done'],
        additionalProperties: false,
      },
    },
  },
  required: ['columns', 'rows'],
  additionalProperties: false,
  'x-flyb-render': {
    mode: 'table',
    rowsPath: '/rows',
    columns: [
      { path: '/id', label: 'ID' },
      { path: '/title', label: 'Task' },
      { path: '/done', label: 'Complete' },
    ],
  },
};

export type DiagnosticCode =
  | 'document-schema-binding-invalid'
  | 'document-input-unavailable'
  | 'document-schema-unavailable'
  | 'document-schema-compile-error'
  | 'document-parse-error'
  | 'document-schema-violation';
export type LintDiagnostic = {
  code: DiagnosticCode;
  severity: 'error';
  message: string;
  path: string;
  documentPath?: string;
  schemaPath?: string;
  instancePath?: string;
  line?: number;
  column?: number;
};
export type LintOutput = { diagnostics: LintDiagnostic[] };

export const success: LintOutput = { diagnostics: [] };

// Input text: id,title,done\n001,Write tests,no\n
export const validationFailure: LintOutput = {
  diagnostics: [{
    code: 'document-schema-violation',
    severity: 'error',
    message: 'Value must be one of "true" or "false".',
    path: '/rows/0/done',
    documentPath: 'inputs/backlog.todo.csv',
    schemaPath: 'schemas/todo-table.schema.json',
    instancePath: '/rows/0/done',
    line: 2,
    column: 17,
  }],
};

// The schema contains a reference to a separate file.
export const schemaCompileFailure: LintOutput = {
  diagnostics: [{
    code: 'document-schema-compile-error',
    severity: 'error',
    message: 'Schema references must be same-resource fragments.',
    path: 'schemas/todo-table.schema.json',
    schemaPath: 'schemas/todo-table.schema.json',
  }],
};
```

## Verification

### Expected behavior

#### Acceptance criteria

- An input ending in `.todo.json` uses the more specific schema when both `.json` and `.todo.json` are configured.
- A manifest can validate JSON, YAML, and CSV examples and report errors for invalid input in each format. CSV retains a cell such as `001` as a string.
- Lint validates referenced note inputs once each and ignores unreferenced files and report output destinations. Multiple independent failures produce stable ordered diagnostics and exit 1.
- Relative schema paths resolve the same way regardless of the working directory. Absolute or escaping paths and non-fragment schema references fail without network access.
- Annotations change Markdown for opted-in notes only. Changing labels or column ordering does not change lint outcomes.

