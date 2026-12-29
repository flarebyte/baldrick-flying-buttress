// purpose: Declares core domain models in model.go used across validation, pipeline, and CLI layers.
// responsibilities: define canonical data structures; hold stable typed contracts; provide shared semantic primitives
// architecture_notes: Domain types are dependency-light and reused broadly to keep cross-layer contracts explicit and avoid cyclic package coupling.
package domain

type RawReport struct {
	Title       string             `json:"title"`
	Filepath    string             `json:"filepath"`
	Description string             `json:"description"`
	Sections    []RawReportSection `json:"sections"`
}

type RawReportSection struct {
	Description string             `json:"description"`
	Title       string             `json:"title"`
	Arguments   []string           `json:"arguments"`
	Notes       []string           `json:"notes"`
	Sections    []RawReportSection `json:"sections"`
}

type RawNote struct {
	Name      string   `json:"name"`
	Title     string   `json:"title"`
	Markdown  string   `json:"markdown"`
	Filepath  string   `json:"filepath"`
	Arguments []string `json:"arguments"`
	Labels    []string `json:"labels"`
}

type RawRelationship struct {
	FromID string   `json:"from"`
	ToID   string   `json:"to"`
	Label  string   `json:"label"`
	Labels []string `json:"labels"`
}

type RawArgumentDefinition struct {
	Name          string   `json:"name"`
	ValueType     string   `json:"valueType"`
	Scopes        []string `json:"scopes"`
	AllowedValues []string `json:"allowedValues"`
	DefaultValue  any      `json:"defaultValue"`
}

type RawArgumentRegistry struct {
	Version   string                  `json:"version"`
	Arguments []RawArgumentDefinition `json:"arguments"`
}

type RawGraphIntegrityPolicy struct {
	MissingNode          string `json:"missingNode"`
	OrphanNode           string `json:"orphanNode"`
	DuplicateNoteName    string `json:"duplicateNoteName"`
	CrossReportReference string `json:"crossReportReference"`
}

type RawApp struct {
	ConfigPath           string                  `json:"-"`
	Source               string                  `json:"source"`
	Name                 string                  `json:"name"`
	Modules              []string                `json:"modules"`
	SchemasByExtension   any                     `json:"schemasByExtension"`
	Reports              []RawReport             `json:"reports"`
	Notes                []RawNote               `json:"notes"`
	Relationships        []RawRelationship       `json:"relationships"`
	Registry             RawArgumentRegistry     `json:"argumentRegistry"`
	GraphIntegrityPolicy RawGraphIntegrityPolicy `json:"graphIntegrityPolicy"`
}

type Severity string

const (
	SeverityWarning Severity = "warning"
	SeverityError   Severity = "error"
)

type Diagnostic struct {
	Code             string   `json:"code"`
	Severity         Severity `json:"severity"`
	Source           string   `json:"source"`
	Message          string   `json:"message"`
	Location         string   `json:"location"`
	Path             string   `json:"path"`
	NormalizedPath   string   `json:"normalizedPath,omitempty"`
	ConfigPath       string   `json:"configPath,omitempty"`
	ConfigPathAbs    string   `json:"configPathAbsolute,omitempty"`
	ReportTitle      string   `json:"reportTitle,omitempty"`
	ReportID         string   `json:"reportId,omitempty"`
	SectionTitle     string   `json:"sectionTitle,omitempty"`
	NoteName         string   `json:"noteName,omitempty"`
	NoteTitle        string   `json:"noteTitle,omitempty"`
	ArgumentName     string   `json:"argumentName,omitempty"`
	LabelValue       string   `json:"labelValue,omitempty"`
	SubjectLabel     string   `json:"subjectLabel,omitempty"`
	EdgeLabel        string   `json:"edgeLabel,omitempty"`
	CounterpartLabel string   `json:"counterpartLabel,omitempty"`
	RelationshipFrom string   `json:"relationshipFrom,omitempty"`
	RelationshipTo   string   `json:"relationshipTo,omitempty"`
	RelatedNodes     []string `json:"relatedNodes,omitempty"`
	SuggestedFixes   []string `json:"suggestedFixes,omitempty"`
}

type ValidationReport struct {
	Diagnostics []Diagnostic `json:"diagnostics"`
}

func (r ValidationReport) Canonical() ValidationReport {
	if r.Diagnostics == nil {
		r.Diagnostics = []Diagnostic{}
	}
	return r
}

func (r ValidationReport) HasErrors() bool {
	for _, d := range r.Diagnostics {
		if d.Severity == SeverityError {
			return true
		}
	}
	return false
}

type Note struct {
	ID           string
	Label        string
	Title        string
	Markdown     string
	Filepath     string
	LabelsCSV    string
	ArgumentsCSV string
}

type Relationship struct {
	FromID    string
	ToID      string
	Label     string
	LabelsCSV string
}

type Report struct {
	ID    string
	Title string
}

type MarkdownReport struct {
	Title       string
	Filepath    string
	Description string
	Sections    []MarkdownH2Section
}

type MarkdownH2Section struct {
	Title       string
	Description string
	Sections    []MarkdownH3Section
}

type MarkdownH3Section struct {
	Title       string
	Description string
	NoteIDs     []string
	Arguments   []string
	Path        string
	H2Title     string
	ReportTitle string
}

type ArgumentScope string

const (
	ArgumentScopeH3Section ArgumentScope = "h3-section"
	ArgumentScopeNote      ArgumentScope = "note"
	ArgumentScopeRenderer  ArgumentScope = "renderer"
)

type ArgumentValueType string

const (
	ArgumentValueTypeString  ArgumentValueType = "string"
	ArgumentValueTypeStrings ArgumentValueType = "string[]"
	ArgumentValueTypeBoolean ArgumentValueType = "boolean"
	ArgumentValueTypeInt     ArgumentValueType = "int"
	ArgumentValueTypeFloat   ArgumentValueType = "float"
	ArgumentValueTypeEnum    ArgumentValueType = "enum"
)

type ArgumentDefinition struct {
	Name          string
	ValueType     ArgumentValueType
	Scopes        []ArgumentScope
	AllowedValues []string
	DefaultValue  *string
}

type ArgumentRegistry struct {
	Version   string
	Arguments []ArgumentDefinition
}

type PolicySeverity string

const (
	PolicySeverityError   PolicySeverity = "error"
	PolicySeverityWarning PolicySeverity = "warning"
	PolicySeverityIgnore  PolicySeverity = "ignore"
)

type CrossReportPolicy string

const (
	CrossReportPolicyAllow    CrossReportPolicy = "allow"
	CrossReportPolicyDisallow CrossReportPolicy = "disallow"
)

type GraphIntegrityPolicy struct {
	MissingNode          PolicySeverity
	OrphanNode           PolicySeverity
	DuplicateNoteName    PolicySeverity
	CrossReportReference CrossReportPolicy
}

type ValidatedApp struct {
	Name                 string
	ConfigDir            string
	SchemasByExtension   any
	Modules              []string
	Reports              []Report
	MarkdownReports      []MarkdownReport
	Notes                []Note
	Relationships        []Relationship
	Registry             ArgumentRegistry
	DatasetLabels        []string
	GraphIntegrityPolicy GraphIntegrityPolicy
}
