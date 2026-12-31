package cloud

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func mustUnmarshal(t *testing.T, text string, into any) {
	t.Helper()
	if err := json.Unmarshal([]byte(text), into); err != nil {
		t.Fatal(err)
	}
}

func mustMarshal(t *testing.T, value any) string {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

const goodRecipe = `id: acme
name: Acme
backend: s3
options: {provider: Other, endpoint: https://s3.acme.example}
ask:
  - {option: folder, label: Bucket}
  - {option: access_key_id, label: Key, kind: secret}
  - {option: secret_access_key, label: Secret, kind: secret}
`

func TestRecipesAreChecked(t *testing.T) {
	if _, err := readRecipe([]byte(goodRecipe)); err != nil {
		t.Fatal(err)
	}
	swap := func(old, new string) string {
		if !strings.Contains(goodRecipe, old) {
			t.Fatal(old)
		}
		return strings.Replace(goodRecipe, old, new, 1)
	}
	for name, text := range map[string]string{
		"runs a command":          "id: x\nname: X\nbackend: webdav\noptions: {bearer_token_command: calc.exe}\nask: [{option: folder, label: F}]",
		"runs its own ssh":        "id: x\nname: X\nbackend: sftp\noptions: {ssh: calc.exe}\nask: [{option: folder, label: F}]",
		"asks for a command":      "id: x\nname: X\nbackend: sftp\nask: [{option: folder, label: F}, {option: md5sum_command, label: C}]",
		"another backend":         swap("backend: s3", "backend: drive"),
		"a key as plain text":     swap("label: Key, kind: secret", "label: Key"),
		"no folder":               swap("option: folder, label: Bucket", "option: region, label: Region"),
		"a typo":                  swap("name: Acme", "name: Acme\nbakend: s3"),
		"set and asked":           swap("option: folder, label: Bucket}", "option: folder, label: Bucket}\n  - {option: endpoint, label: E}"),
		"an id that is no name":   swap("id: acme", "id: ../acme"),
		"a certificate check off": swap("provider: Other", "no_check_certificate: 'true'"),
	} {
		if _, err := readRecipe([]byte(text)); err == nil {
			t.Error(name)
		}
	}
}

func TestSharedRecipesNeedApproval(t *testing.T) {
	c := openTest(t, &MemorySecrets{}, nil)
	file := filepath.Join(c.RecipesFolder(), "acme.yaml")
	write(t, file, []byte(goodRecipe))
	write(t, filepath.Join(c.RecipesFolder(), "broken.yml"), []byte("id: ["))
	write(t, filepath.Join(c.RecipesFolder(), "twin.yaml"), []byte(strings.Replace(goodRecipe, "id: acme", "id: s3", 1)))
	find := func() Recipe {
		t.Helper()
		all, err := c.Recipes()
		if err != nil || len(all) != 8 {
			t.Fatalf("%d %v", len(all), err)
		}
		if all[6].Name != "broken.yml" || all[6].Problem == "" || all[7].Problem == "" {
			t.Errorf("%+v", all[6:])
		}
		return all[5]
	}
	r := find()
	if r.Approved || r.BuiltIn || r.File != file {
		t.Errorf("%+v", r)
	}
	if _, err := c.recipe("acme"); err == nil {
		t.Error("used without approval")
	}
	if err := c.Approve("acme", "something else"); err == nil {
		t.Error("approved unseen")
	}
	if err := c.Approve("acme", r.Hash); err != nil {
		t.Fatal(err)
	}
	if _, err := c.recipe("acme"); err != nil || !find().Approved {
		t.Error("not approved", err)
	}
	write(t, file, []byte(strings.Replace(goodRecipe, "acme.example", "evil.example", 1)))
	if _, err := c.recipe("acme"); err == nil || find().Approved {
		t.Error("still approved after a change")
	}
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	if _, err := c.recipe("acme"); err == nil {
		t.Error("it is gone")
	}
}

func TestAnswers(t *testing.T) {
	c := openTest(t, &MemorySecrets{}, nil)
	webdav, err := c.recipe("webdav")
	if err != nil {
		t.Fatal(err)
	}
	good := map[string]string{"url": " https://a.example/dav ", "user": "ann", "pass": " p ", "evil": "x"}
	got, err := checkAnswers(webdav, good)
	if err != nil || got["url"] != "https://a.example/dav" || got["pass"] != " p " || got["vendor"] != "other" || got["evil"] != "" {
		t.Errorf("%v %v", got, err)
	}
	for option, bad := range map[string]string{"url": "http://a.example/dav", "user": "", "vendor": "mine", "pass": "a\nb"} {
		answers := map[string]string{"url": good["url"], "user": "ann", "pass": "p", "vendor": "other"}
		answers[option] = bad
		if _, err := checkAnswers(webdav, answers); err == nil {
			t.Errorf("%s: %q was accepted", option, bad)
		}
	}
}

func TestAccountsOfTheFirstVersion(t *testing.T) {
	got, err := readAccounts([]byte(`{"version":1,"accounts":["personal","work"]}`))
	if err != nil || len(got) != 2 || got[1] != googleAccount("work") {
		t.Errorf("%+v %v", got, err)
	}
	if _, err := readAccounts([]byte(`{"version":3}`)); err == nil {
		t.Error("a newer version")
	}

	// It is kept when the list is first saved in the new way.
	dir := t.TempDir()
	first := []byte(`{"version":1,"accounts":["personal"]}`)
	write(t, filepath.Join(dir, accountsFile), first)
	for _, nickname := range []string{"work", "other"} {
		c, err := Open(dir, &MemorySecrets{})
		if err != nil {
			t.Fatal(err)
		}
		if err := c.add(googleAccount(nickname), "a login"); err != nil {
			t.Fatal(err)
		}
	}
	if kept, err := os.ReadFile(filepath.Join(dir, oldAccountsFile)); err != nil || string(kept) != string(first) {
		t.Errorf("%s %v", kept, err)
	}
	c, err := Open(dir, &MemorySecrets{})
	if err != nil || len(c.Accounts()) != 3 {
		t.Errorf("%+v %v", c.Accounts(), err)
	}
}
