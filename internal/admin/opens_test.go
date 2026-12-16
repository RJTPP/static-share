package admin

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestOpensInState(t *testing.T) {
	b := loggedIn(t)
	id := b.site("Trip").ID
	file := filepath.Join(b.dir, "opens", id+".json")
	b.says(b.get("/api/state"), 200, `"opens":[]`, `"last":""`)
	b.says(b.ask("PUT", "settings", `{"timeZone":"Asia/Bangkok"}`), 200)
	zone, err := time.LoadLocation("Asia/Bangkok")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	day := func(back int) string { return now.In(zone).AddDate(0, 0, -back).Format(time.DateOnly) }
	write := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(name, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(file, `{"last":"`+now.UTC().Format(time.RFC3339)+`","days":{"`+day(0)+`":2,"`+day(3)+`":5}}`)
	b.says(b.get("/api/state"), 200, `"opens":[5,0,0,2]`, `"last":"`+now.UTC().Format(time.RFC3339)+`"`, `"today":"`+day(0)+`"`)
	write(file, "nonsense") // it shows nothing, and the rest still works
	b.says(b.get("/api/state"), 200, `"opens":[]`, `"name":"Trip"`)

	gone := filepath.Join(b.dir, "opens", "00000000000000aa.json")
	write(gone, "{}")
	b.restart()
	if _, err := os.Stat(gone); err == nil {
		t.Error("the counts of a site that does not exist are kept")
	}
	b.says(b.ask("DELETE", "sites/"+id, ""), 200)
	if _, err := os.Stat(file); err == nil {
		t.Error("the counts outlived their site")
	}
}
