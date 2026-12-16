package admin

import (
	"os"
	"path/filepath"
	"testing"
)

type groupsAnswer struct {
	ID     string
	Groups []group
}

func TestGroups(t *testing.T) {
	b := loggedIn(t)
	one, two, three := b.site("One").ID, b.site("Two").ID, b.site("Three").ID
	b.says(b.get("/api/state"), 200, `"groups":[]`)

	var a groupsAnswer
	b.answer(b.ask("POST", "groups", `{"name":" Family ","sites":["`+one+`","`+two+`","`+one+`","0000000000000000"]}`), &a)
	family := a.ID
	if len(a.Groups) != 1 || a.Groups[0].Name != "Family" || len(a.Groups[0].Sites) != 2 {
		t.Fatalf("groups = %+v", a.Groups)
	}
	b.says(b.ask("POST", "groups", `{"name":"FAMILY"}`), 422, "already have this group")
	b.says(b.ask("POST", "groups", `{"name":" "}`), 422, "Type a name")

	// A site is in one group only.
	b.answer(b.ask("POST", "groups", `{"name":"Work","sites":["`+two+`","`+three+`"]}`), &a)
	work := a.ID
	if len(a.Groups[0].Sites) != 1 || len(a.Groups[1].Sites) != 2 {
		t.Errorf("groups = %+v", a.Groups)
	}
	b.answer(b.ask("PUT", "sites/"+one+"/group", `{"group":"`+work+`"}`), &a)
	if len(a.Groups[0].Sites) != 0 || len(a.Groups[1].Sites) != 3 {
		t.Errorf("after moving: %+v", a.Groups)
	}
	b.says(b.ask("PUT", "sites/"+one+"/group", `{"group":"nothing"}`), 404)
	b.answer(b.ask("PUT", "sites/"+one+"/group", `{"group":""}`), &a)
	if len(a.Groups[1].Sites) != 2 {
		t.Errorf("the failed move changed something: %+v", a.Groups)
	}
	b.answer(b.ask("PATCH", "groups/"+family, `{"name":"family","sites":["`+two+`"]}`), &a)
	if a.Groups[0].Name != "family" || len(a.Groups[0].Sites) != 1 || len(a.Groups[1].Sites) != 1 {
		t.Errorf("after editing: %+v", a.Groups)
	}

	b.restart()
	b.says(b.ask("DELETE", "sites/"+two, ""), 200)
	b.answer(b.ask("DELETE", "groups/"+work, ""), &a)
	if len(a.Groups) != 1 || len(a.Groups[0].Sites) != 0 || len(b.sites()) != 2 {
		t.Errorf("groups = %+v, %d sites", a.Groups, len(b.sites()))
	}
	b.says(b.ask("DELETE", "groups/"+work, ""), 404)
	b.says(b.ask("PATCH", "groups/"+work, `{"name":"x"}`), 404)
}

// TestDamagedGroups checks that the sites can still be reached.
func TestDamagedGroups(t *testing.T) {
	b := loggedIn(t)
	id := b.site("One").ID
	if err := os.WriteFile(filepath.Join(b.dir, groupsFile), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	b.says(b.get("/api/state"), 200, id, `"groups":[]`)
	b.says(b.ask("POST", "groups", `{"name":"x"}`), 500) // it must not be written over
	b.says(b.ask("DELETE", "sites/"+id, ""), 200)
}
