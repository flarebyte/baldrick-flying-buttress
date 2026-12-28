export type Todo = {
  title: string;
  done: boolean;
  todoNotes: string;
  todoScript: string;
  todoTags: string[];
};

// A JSON input or a YAML input produces the same value.
export const todo: Todo = {
  title: 'Write tests',
  done: false,
  todoNotes: 'Exercise the validation workflow.',
  todoScript: 'flyb lint documents --config ./doc/project.flyb.cue',
  todoTags: ['design', 'e2e'],
};

// Input text: id,title,done\n001,Write tests,false\n
export type CsvDocument = {
  columns: string[];
  rows: Record<string, string>[];
};
export const csvDocument: CsvDocument = {
  columns: ['id', 'title', 'done'],
  rows: [{ id: '001', title: 'Write tests', done: 'false' }],
};

export type MarkdownAnnotation =
  | { type: 'heading'; level: 1 | 2 | 3 | 4 | 5 | 6 }
  | { type: 'code'; language?: string }
  | { type: 'paragraph' }
  | { type: 'bullet-list' }
  | { type: 'hidden' };

// Schema for the markdown keyword value on an object-valued schema node.
export const markdownKeywordSchema = {
  type: 'object',
  required: ['type'],
  oneOf: [
    {
      properties: {
        type: { const: 'heading' },
        level: { type: 'integer', minimum: 1, maximum: 6 },
      },
      required: ['level'],
    },
    {
      properties: {
        type: { const: 'code' },
        language: { type: 'string', minLength: 1 },
      },
    },
    { properties: { type: { const: 'paragraph' } } },
    { properties: { type: { const: 'bullet-list' } } },
    { properties: { type: { const: 'hidden' } } },
  ],
  unevaluatedProperties: false,
} as const;

// Bundle this meta-schema locally and validate supported schema nodes only during opted-in rendering.
export const markdownExtensionSchema = {
  type: ['object', 'boolean'],
  properties: { markdown: markdownKeywordSchema },
} as const;

export type JsonSchema =
  | boolean
  | {
      $schema?: 'https://json-schema.org/draft/2020-12/schema';
      type?: 'object' | 'array' | 'string' | 'boolean';
      properties?: Record<string, JsonSchema>;
      required?: string[];
      additionalProperties?: boolean;
      items?: JsonSchema;
      anyOf?: JsonSchema[];
      minLength?: number;
      pattern?: string;
      const?: string[];
      enum?: string[];
      markdown?: MarkdownAnnotation;
    };

export const todoSchema: JsonSchema = {
  $schema: 'https://json-schema.org/draft/2020-12/schema',
  type: 'object',
  properties: {
    title: { type: 'string', minLength: 1, markdown: { type: 'heading', level: 3 } },
    done: { type: 'boolean', markdown: { type: 'hidden' } },
    todoNotes: { type: 'string', markdown: { type: 'paragraph' } },
    todoScript: { type: 'string', markdown: { type: 'code', language: 'sh' } },
    todoTags: { type: 'array', items: { type: 'string' }, markdown: { type: 'bullet-list' } },
  },
  required: ['title', 'done', 'todoNotes', 'todoScript', 'todoTags'],
  additionalProperties: false,
};

export const todoTableSchema: JsonSchema = {
  $schema: 'https://json-schema.org/draft/2020-12/schema',
  type: 'object',
  properties: {
    columns: { const: ['id', 'title', 'done'], markdown: { type: 'hidden' } },
    rows: {
      type: 'array',
      items: {
        type: 'object',
        properties: {
          id: { type: 'string', pattern: '^[0-9]+$' },
          title: { type: 'string', minLength: 1, markdown: { type: 'paragraph' } },
          done: { enum: ['true', 'false'], markdown: { type: 'hidden' } },
        },
        required: ['id', 'title', 'done'],
        additionalProperties: false,
      },
    },
  },
  required: ['columns', 'rows'],
  additionalProperties: false,
};

// The CSV example produces one paragraph. Its header, ID, and status are omitted.
export const csvMarkdown = 'Write tests';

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

// "Write tests" passes the first branch. The hidden hint still blocks rendering.
export const unsupportedHiddenSchema: JsonSchema = {
  type: 'object',
  properties: {
    title: {
      anyOf: [{ type: 'string' }, { type: 'boolean', markdown: { type: 'hidden' } }],
    },
  },
};

export const renderFailure = {
  exitCode: 2,
  stderr: 'inputs/weekly.todo.json: schemas/todo.schema.json: hidden annotation at /properties/title/anyOf/1/markdown cannot be applied during rendering',
} as const;
