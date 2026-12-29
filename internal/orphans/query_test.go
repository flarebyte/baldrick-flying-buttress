package orphans

import (
	"testing"

	"github.com/flarebyte/baldrick-flying-buttress/internal/domain"
)

func TestQueryValidate(t *testing.T) {
	if err := (Query{Direction: DirectionOut}).Validate(); err == nil {
		t.Fatal("expected missing subject label error")
	}
	for _, direction := range []Direction{DirectionIn, DirectionOut, DirectionEither} {
		if err := (Query{SubjectLabel: "flow", Direction: direction}).Validate(); err != nil {
			t.Errorf("direction %q rejected: %v", direction, err)
		}
	}
	if err := (Query{SubjectLabel: "flow", Direction: "sideways"}).Validate(); err == nil {
		t.Fatal("expected invalid direction error")
	}
}

func TestRelationshipMatchesDirection(t *testing.T) {
	relationship := domain.Relationship{FromID: "from", ToID: "to"}
	for _, test := range []struct {
		direction Direction
		subject   string
		wantID    string
		want      bool
	}{
		{direction: DirectionIn, subject: "to", wantID: "from", want: true},
		{direction: DirectionIn, subject: "from"},
		{direction: DirectionOut, subject: "from", wantID: "to", want: true},
		{direction: DirectionOut, subject: "to"},
		{direction: DirectionEither, subject: "from", wantID: "to", want: true},
		{direction: DirectionEither, subject: "to", wantID: "from", want: true},
		{direction: DirectionEither, subject: "other"},
		{direction: "unknown", subject: "from"},
	} {
		gotID, got := relationshipMatchesDirection(relationship, test.subject, test.direction)
		if got != test.want || gotID != test.wantID {
			t.Errorf("direction %q for %q = %q, %v; want %q, %v", test.direction, test.subject, gotID, got, test.wantID, test.want)
		}
	}
}

func TestFindFiltersRelationshipsAndCounterparts(t *testing.T) {
	app := domain.ValidatedApp{
		Notes: []domain.Note{
			{ID: "a", Label: "subject"},
			{ID: "b", Label: "subject"},
			{ID: "tool", Label: "tool"},
			{ID: "wrong", Label: "other"},
		},
		Relationships: []domain.Relationship{
			{FromID: "a", ToID: "tool", Label: "uses"},
			{FromID: "wrong", ToID: "b", Label: "uses"},
			{FromID: "a", ToID: "b", Label: "unrelated"},
		},
	}
	got := Find(app, Query{SubjectLabel: "subject", EdgeLabel: "uses", CounterpartLabel: "tool", Direction: DirectionOut})
	if len(got) != 1 || got[0].ID != "b" {
		t.Fatalf("unexpected outgoing orphan set: %#v", got)
	}
	got = Find(app, Query{SubjectLabel: "subject", EdgeLabel: "uses", CounterpartLabel: "other", Direction: DirectionIn})
	if len(got) != 1 || got[0].ID != "a" {
		t.Fatalf("unexpected incoming orphan set: %#v", got)
	}
	got = Find(app, Query{SubjectLabel: "subject", Direction: DirectionEither})
	if len(got) != 0 {
		t.Fatalf("all subjects have a relationship, got orphans %#v", got)
	}
	got = Find(app, Query{SubjectLabel: "subject", Direction: "unknown"})
	if len(got) != 2 {
		t.Fatalf("unknown direction should not match relationships: %#v", got)
	}
}
