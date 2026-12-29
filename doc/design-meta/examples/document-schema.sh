# Run from the project root or provide the full manifest path from elsewhere.
flyb lint documents --config ./doc/project.flyb.cue

# Only opted-in notes use the schema's presentation hints.
flyb generate markdown --config ./doc/project.flyb.cue

# If this manifest uses the unsupported hidden example, lint can succeed.
# Generation exits 2, writes a diagnostic to stderr, and leaves outputs untouched.
flyb lint documents --config ./doc/unsupported-hidden.flyb.cue
flyb generate markdown --config ./doc/unsupported-hidden.flyb.cue
