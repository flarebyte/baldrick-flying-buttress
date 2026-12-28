package flyb

#documentSchemaNotes: [
  {
    name: "document-schema.scope"
    title: "Validate and present document inputs"
    markdown: """
      Use JSON Schema Draft 2020-12 to validate JSON, YAML, and CSV documents referenced by a Flyb manifest. The manifest selects a schema by filename suffix. A separate Markdown rendering option uses presentation hints from that schema.

      A project maintainer can run lint before generating reports or in CI. A report author can use the same schema to select Markdown headings, paragraphs, code blocks, and lists, and to hide values.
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

      Use `github.com/santhosh-tekuri/jsonschema/v6` to compile and validate schemas. Default to Draft 2020-12 and reject declarations for other drafts in the first release. Allow same-resource fragment references such as `#/$defs/todo`. Reject other references, including relative references to another file and remote references. Compile once per distinct resolved schema path per invocation. Use the bundled-resource policy below.
      """
    labels: ["design", "document-schema"]
  },
  {
    name: "document-schema.resources"
    title: "Register the rendering vocabulary and meta-schema locally"
    markdown: """
      In v1, bundle the rendering vocabulary and its `markdown` extension meta-schema with the Flyb binary. Use the validator’s bundled Draft 2020-12 dialect and standard vocabulary resources. Resource URIs identify registered resources, including when the URI has an HTTPS form. The compiler never issues network requests, looks for a previously downloaded cache entry, or opens an undeclared external resource. An unknown dialect, vocabulary, or external resource fails resolution locally.

      Compile input document schemas under the standard Draft 2020-12 validation dialect. A schema can use the standard `$schema` identifier or omit it. Instance validation ignores `markdown` and lint does not enable the rendering vocabulary.

      On the first use of schema-driven rendering, bootstrap the extension meta-schema with `jsonschema/v6`. Create a local compiler with `UseLoader` set to reject unregistered resources. Use `AddResource` to load the embedded meta-schema, then compile it against the bundled standard dialect. Register the compiled meta-schema with the Markdown vocabulary using `RegisterVocabulary` in the rendering compiler before compiling consumer resources for rendering. Compile the extension meta-schema once per invocation. Apply it separately to supported schema nodes of opted-in notes. Malformed annotations fail this rendering check without changing standard schema compilation or lint outcomes. Failure to compile the built-in extension meta-schema is a runtime error in the rendering invocation.

      The v1 registry contains only resources bundled with the program and document schemas explicitly read through the manifest-relative bindings. The approved standard dialect resources are available internally for meta-schema validation. Loading an application schema does not authorize it to load other files or network resources. Public identifiers for the rendering vocabulary and meta-schema are an implementation decision.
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
      An object-valued JSON Schema node can use the custom `markdown` keyword to describe how the corresponding instance value appears in Markdown. Boolean schema nodes carry no annotation. A file-backed note opts in using `arguments: ["render-document=schema"]`. Notes without this argument retain their current rendering.

      The keyword value is an object with a required `type`. Its five variants are `heading` with a required integer `level` from 1 through 6, `code` with an optional nonempty string `language`, `paragraph`, `bullet-list`, and `hidden`. The last three take only `type`. The keyword schema uses `oneOf` and `unevaluatedProperties: false`, as shown in the typed example. Apply the extension meta-schema to each supported schema node. A property named `markdown` in an instance remains ordinary document data.

      **Proposed v1 rendering behavior**

      - `heading` renders a nonempty single-line string as a Markdown heading at the specified level. `paragraph` renders a scalar as escaped plain text. `code` renders a string in a fenced block, with a fence longer than any run of backticks in the string. Use the optional language as the info string when it is a safe language token made of ASCII letters, digits, underscores, plus signs, or hyphens. Otherwise omit the info string.
      - `bullet-list` renders an array of scalars as escaped Markdown list items in source order. Strings render as text, and numbers, booleans, and null use JSON spelling. Normalize line breaks in a scalar list item to spaces so each value occupies one list item.
      - `hidden` emits nothing for the value or any descendant. Headings, paragraphs, and code blocks consume only scalar values and never serialize objects or arrays. A bullet list cannot enclose annotated item schemas, so list output cannot bypass an item-level `hidden` hint.

      Start at the root schema and follow literal `properties` and array `prefixItems` and `items` nodes. Unannotated containers pass through to these children, and unannotated leaves emit nothing. Visit present object properties in lexical key order and array elements by index. A prefix schema covers its index and `items` covers the remaining elements. Join emitted blocks with a blank line. Absent optional values produce no block. A renderer does not choose branches or follow references for annotations under `$ref`, `$dynamicRef`, `allOf`, `oneOf`, `anyOf`, conditionals, or pattern properties in v1. Place a `hidden` hint directly on a supported node to suppress its value. JSON Schema validation still follows its applicable keywords.

      Lint ignores presentation annotations and still rejects malformed JSON or invalid JSON Schema during compilation. The renderer checks the keyword shape at supported schema locations, then validates the complete projected document and renders it. A missing schema, absence of supported annotations, malformed annotation, or a value incompatible with its rendering mode produces a rendering diagnostic for that note. A diagnostic can identify the offending schema or instance location. A correctly annotated schema can render no blocks, for example when all values are hidden. Rendering cannot execute code, evaluate templates, fetch resources, or change the document projection.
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
      - With networking disabled and no schema cache, a fresh Flyb process lints standard Draft 2020-12 inputs and renders an opted-in note using the bundled vocabulary and locally compiled meta-schema.
      - A schema naming an unregistered external dialect, vocabulary, or resource fails locally without attempting network access. An ordinary Draft 2020-12 schema without rendering annotations still validates.
      - All five `markdown` variants render for opted-in notes according to their contracts. Unannotated notes retain existing output.
      - Malformed annotations fail rendering while leaving lint results unchanged. Boolean schemas validate normally and do not provide rendering annotations.
      - Equivalent documents render in the same documented order even when JSON or YAML object key order differs. A hidden value or descendant never appears in output, including through an ancestor list, paragraph, or code block.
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
    name: "document-schema.example.rendered"
    title: "Expected Markdown for the JSON or YAML todo"
    filepath: "examples/document-schema-rendered.md"
    labels: ["design", "document-schema"]
  },
  {
    name: "document-schema.example.commands"
    title: "Run the lint and generation commands"
    filepath: "examples/document-schema.sh"
    labels: ["design", "document-schema"]
  },
]
