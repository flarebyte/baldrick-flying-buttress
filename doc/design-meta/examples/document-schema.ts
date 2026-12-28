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
