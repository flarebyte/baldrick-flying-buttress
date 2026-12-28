package flyb

#documentSchemaNotes: [
  {
    name: "document-schema.scope"
    title: "Validate and present document inputs"
    markdown: """
      Use JSON Schema Draft 2020-12 to validate JSON, YAML, and CSV documents referenced by a Flyb manifest. The manifest selects a schema by filename suffix. A separate Markdown rendering option uses presentation hints from that schema.

      A project maintainer can run lint before generating reports or in CI. A report author can use the same schema to specify field labels, column labels, and display order.
      """
    labels: ["design", "document-schema"]
  },
  {
    name: "document-schema.bindings"
    title: "Map compound suffixes to relative schema paths"
    markdown: """
      Add an optional top-level `schemasByExtension` map to the `*.flyb.cue` manifest. A key is a case-sensitive literal suffix beginning with a dot and ending in `.json`, `.yaml`, `.yml`, or `.csv`. Keys preserve the dot delimiter, so `.todo.json` matches `weekly.todo.json`. If more than one suffix matches, the longest wins. For example, `.todo.json` takes precedence over `.json`.

      Each value is a relative path to a JSON Schema file, resolved from the loaded manifest directory. A note path uses the same existing manifest-relative base. Absolute paths, URLs, and paths or symlinks that escape this directory are invalid for schemas and matched document inputs. File reads must honor the existing input-size and cancellation policy.

      The manifest first validates the shape and path syntax of the bindings. Lint walks all `notes[].filepath` input references, including notes absent from reports. It skips nonmatching paths, inline Markdown, schema declarations themselves, and `reports[].filepath` output destinations. It opens a schema only when a referenced input selects it. Distinct note references to the same normalized path are checked once. The command walks neither the filesystem nor files linked from the documents.
      """
    labels: ["design", "document-schema"]
  },
  {
    name: "document-schema.transform"
    title: "Project each document into a JSON-compatible value"
    markdown: """
      Dispatch by the final extension of the selected document and validate its complete projected value. Follow Corkboard’s internal `docformat.Project` and `projectCSV` design for strict JSON and CSV. Keep the projection internal to Flyb because Go’s `internal` package boundary prevents importing Corkboard’s transformer.

      - JSON accepts one UTF-8 value with exact numeric values. Reject duplicate object keys and trailing content.
      - YAML accepts one UTF-8, JSON-compatible YAML document. Preserve scalar types and reject duplicate or non-string mapping keys, aliases, merge keys, custom tags, and extra documents. Preserve source locations where the YAML parser provides them.
      - CSV projects to an object with `columns` in header order and `rows` in source order. Each row is an object keyed by the headers. Cells remain strings, including empty strings, leading zeros, and quoted whitespace. Reject missing, empty, or duplicate headers, malformed quoting, and rows of the wrong width. Keep header and cell positions for diagnostics. A header-only file projects to an empty `rows` array.

      Use `github.com/santhosh-tekuri/jsonschema/v6` to compile and validate schemas. Default to Draft 2020-12 and reject declarations for other drafts in the first release. Allow same-resource fragment references such as `#/$defs/todo`. Reject other references, including relative references to another file and remote references. The compiler must use a loader that cannot fetch resources from disk or the network beyond the explicitly loaded schema. Compile once per distinct resolved schema path per invocation.
      """
    labels: ["design", "document-schema"]
  },
  {
    name: "document-schema.lint"
    title: "Lint referenced documents for CI"
    markdown: """
      Run `flyb lint documents --config PATH`. The command resolves the manifest, checks selected inputs, and returns a JSON `diagnostics` array on stdout using the existing lint envelope. Each document finding includes its manifest-relative `documentPath`, the selected `schemaPath`, and an RFC 6901 `instancePath` for validation failures. The empty pointer identifies the root value. Include 1-based `line` and `column` when the source location is known.

      Use `document-schema-binding-invalid` for invalid bindings, `document-input-unavailable` for missing or unreadable documents, `document-schema-unavailable` for missing or unreadable schema files, `document-schema-compile-error` for malformed JSON Schema or unsupported references, `document-parse-error` for projection failures, and `document-schema-violation` for invalid projected values. Continue with independent documents after input errors. Emit one finding for a failed shared schema with `schemaPath` and skip its documents. A schema-level finding can omit `documentPath`. Order diagnostics by document path, schema path, instance pointer, code, and message, using normalized relative paths and lexical sort order.

      Exit 0 with an empty diagnostics array when all selected inputs pass, or when no inputs match. Exit 1 for findings that block validation. Use exit 2 and stderr for command or runtime failures that prevent normal lint output, such as cancellation or inability to write the result. Lint reads inputs without rendering reports, creating files, or modifying documents.
      """
    labels: ["design", "document-schema"]
  },
  {
    name: "document-schema.render"
    title: "Render with optional schema annotations"
    markdown: """
      Add a root `x-flyb-render` annotation to the JSON Schema. A file-backed note opts in using `arguments: ["render-document=schema"]`. Notes without this argument retain the current rendering. Lint ignores the presentation annotation and still rejects malformed JSON or an invalid JSON Schema during schema compilation. Flyb interprets the annotation separately when generating Markdown for an opted-in note.

      Support two presentation modes. `fields` renders ordered labeled values selected by JSON Pointers relative to the projected document. `table` selects an array with `rowsPath` and renders an ordered set of labeled columns using pointers relative to each row. The CSV form uses `/rows`. Omit absent fields in fields mode. Render absent cells as empty table cells. Render scalar values as text and structured values as compact JSON with deterministic object key ordering. Use Markdown escaping for labels and values. Display order follows the declared hints and the projected row order.

      An opted-in note with no matching schema or annotation, malformed hints, an invalid projected document, or a table pointer that does not resolve to an array produces a rendering diagnostic. Rendering hints cannot run code, evaluate templates, fetch resources, or change the document projection.
      """
    labels: ["design", "document-schema"]
  },
  {
    name: "document-schema.acceptance"
    title: "Acceptance criteria"
    markdown: """
      - An input ending in `.todo.json` uses the more specific schema when both `.json` and `.todo.json` are configured.
      - A manifest can validate JSON, YAML, and CSV examples and report errors for invalid input in each format. CSV retains a cell such as `001` as a string.
      - Lint validates referenced note inputs once each and ignores unreferenced files and report output destinations. Multiple independent failures produce stable ordered diagnostics and exit 1.
      - Relative schema paths resolve the same way regardless of the working directory. Absolute or escaping paths and non-fragment schema references fail without network access.
      - Annotations change Markdown for opted-in notes only. Changing labels or column ordering does not change lint outcomes.
      """
    labels: ["design", "document-schema"]
  },
  {
    name: "document-schema.example.manifest"
    title: "Manifest fragment"
    filepath: "examples/document-schema.cue"
    labels: ["design", "document-schema"]
  },
  {
    name: "document-schema.example.payloads"
    title: "Typed schema, projection, and lint examples"
    filepath: "examples/document-schema.ts"
    labels: ["design", "document-schema"]
  },
  {
    name: "document-schema.example.commands"
    title: "Run the lint and generation commands"
    filepath: "examples/document-schema.sh"
    labels: ["design", "document-schema"]
  },
]
