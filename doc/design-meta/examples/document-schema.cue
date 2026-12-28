package flyb

// Proposed fields for a consumer's *.flyb.cue.
schemasByExtension: {
    ".todo.json": "schemas/todo.schema.json"
    ".todo.yaml": "schemas/todo.schema.json"
    ".todo.csv":  "schemas/todo-table.schema.json"
}

notes: [
    {name: "todo.weekly", title: "Weekly todo", filepath: "inputs/weekly.todo.json", arguments: ["render-document=schema"]},
    {name: "todo.inbox", title: "Inbox todo", filepath: "inputs/inbox.todo.yaml"},
    {
        name: "todo.backlog"
        title: "Todo backlog"
        filepath: "inputs/backlog.todo.csv"
        arguments: ["render-document=schema"]
    },
]
