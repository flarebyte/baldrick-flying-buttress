# Run from the project root or provide the full manifest path from elsewhere.
flyb lint documents --config ./doc/project.flyb.cue

# Only opted-in notes use the schema's presentation hints.
flyb generate markdown --config ./doc/project.flyb.cue
