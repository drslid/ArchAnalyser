package store

import (
	"errors"
	"testing"
)

func adrProject(t *testing.T, s *Store, id string) {
	t.Helper()
	if _, err := s.DB.Exec(`INSERT INTO spaces (id, name, created_at) VALUES (?, 'S', ?) ON CONFLICT DO NOTHING`, "sp", Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec(`INSERT INTO projects (id, space_id, name, created_at) VALUES (?, 'sp', ?, ?)`, id, id, Now()); err != nil {
		t.Fatal(err)
	}
}

func TestADRs(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	adrProject(t, s, "p1")
	adrProject(t, s, "p2")

	a := &ADR{ProjectID: "p1", Title: "Use Aurora", Status: "accepted", ResourceIDs: []string{"arn:db", "arn:svc"}}
	b := &ADR{ProjectID: "p1", Title: "Use DynamoDB", Status: "proposed"}
	other := &ADR{ProjectID: "p2", Title: "Elsewhere", Status: "proposed"}
	for _, x := range []*ADR{a, b, other} {
		if err := s.CreateADR(x); err != nil {
			t.Fatal(err)
		}
	}
	if a.Number != 1 || b.Number != 2 || other.Number != 1 {
		t.Fatalf("numbers are per project: %d %d %d", a.Number, b.Number, other.Number)
	}
	if err := s.CreateADR(&ADR{ProjectID: "nope", Title: "x", Status: "proposed"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown project: %v", err)
	}
	if err := s.CreateADR(&ADR{ProjectID: "p1", Title: "x", Status: "wrong"}); err == nil {
		t.Fatal("unknown status accepted")
	}

	list, err := s.ListADRs("p1", "")
	if err != nil || len(list) != 2 || list[0].ID != a.ID || list[1].Number != 2 || list[1].ResourceIDs == nil {
		t.Fatalf("list: %v %+v", err, list)
	}
	if linked, _ := s.ListADRs("p1", "arn:svc"); len(linked) != 1 || linked[0].ID != a.ID {
		t.Fatalf("linked to a resource: %+v", linked)
	}
	if linked, _ := s.ListADRs("p1", "arn"); len(linked) != 0 {
		t.Fatalf("a resource ID matches as a whole only: %+v", linked)
	}

	// the number of a deleted record is not given again
	if err := s.DeleteADR(b.ID); err != nil {
		t.Fatal(err)
	}
	c := &ADR{ProjectID: "p1", Title: "Third", Status: "accepted"}
	s.CreateADR(c)
	if c.Number != 3 {
		t.Fatalf("number reused: %d", c.Number)
	}

	a.Status, a.SupersededBy, a.ResourceIDs = "superseded", c.ID, nil
	if err := s.UpdateADR(a); err != nil {
		t.Fatal(err)
	}
	got, _ := s.GetADR(a.ID)
	if got.Status != "superseded" || got.SupersededBy != c.ID || len(got.ResourceIDs) != 0 || got.Number != 1 || got.CreatedAt != a.CreatedAt {
		t.Fatalf("updated: %+v", got)
	}
	// deleting the superseding record clears the link and nothing else
	s.DeleteADR(c.ID)
	if got, _ = s.GetADR(a.ID); got.SupersededBy != "" || got.Status != "superseded" {
		t.Fatalf("after delete: %+v", got)
	}
	if err := s.UpdateADR(&ADR{ID: "nope", Status: "proposed"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("update unknown: %v", err)
	}
	if err := s.DeleteADR("nope"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("delete unknown: %v", err)
	}
	// records go with their project
	s.DB.Exec(`DELETE FROM projects WHERE id = 'p1'`)
	if list, _ := s.ListADRs("p1", ""); len(list) != 0 {
		t.Fatalf("records left after the project: %+v", list)
	}
}
