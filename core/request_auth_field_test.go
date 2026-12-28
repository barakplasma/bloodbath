package core_test

import (
	"errors"
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/types"
)

// PocketOne: OnRequestAuthField answers @request.auth.* in a rule, which can ask whether a value is among them and
// nothing else.
func TestOnRequestAuthField(t *testing.T) {
	app, _ := tests.NewTestApp()
	defer app.Cleanup()

	record, err := app.FindFirstRecordByFilter("demo2", "id != ''")
	if err != nil {
		t.Fatal(err)
	}
	auth, err := app.FindAuthRecordByEmail("users", "test@example.com")
	if err != nil {
		t.Fatal(err)
	}
	var values []string
	var fail error
	var fields []string
	app.OnRequestAuthField().BindFunc(func(e *core.RequestAuthFieldEvent) error {
		fields = append(fields, e.Field)
		if e.Auth.Id != auth.Id {
			t.Errorf("auth %v", e.Auth)
		}
		if e.Field == "grants_name" {
			e.Values = []string{"other"}
			return nil
		}
		if e.Field != "grants.name" {
			return e.Next()
		}
		e.Values = values
		return fail
	})
	check := func(rule string, want bool) {
		t.Helper()
		rule = strings.NewReplacer("F", "@request.auth.grants.name", "G", "@request.auth.grants_name").Replace(rule)
		info := &core.RequestInfo{Auth: auth}
		got, err := app.CanAccessRecord(record, info, types.Pointer(rule))
		if got != want {
			t.Errorf("%s with %q: %v (%v), want %v", rule, values, got, err, want)
		}
	}

	values = []string{"a", "b"}
	check(`F ?= "a"`, true)
	check(`"b" ?= F`, true)
	check(`F ?= "c"`, false)
	check(`F ?= "a" && F ?= "b"`, true) // each on its own
	check(`F ?= "a" && F ?= "c"`, false)
	check(`F ?= "c" || F ?= "b"`, true)
	check(`F ?= "c" || id != ""`, true)
	check(`F ?= "a" && @request.auth.id = ""`, false)
	check(`F ?= "a" && G ?= "other"`, true)
	check(`F ?= "other" && G ?= "other"`, false)
	check(`F ?= title`, false)
	check(`F ?= @request.query.x`, false)
	check(`F ?= ""`, false)
	values = []string{record.GetString("title")}
	check(`F ?= title`, true)
	check(`title ?= F`, true)
	check(`F ?= title:lower`, strings.ToLower(values[0]) == values[0])
	values = []string{""}
	check(`F ?= "a"`, false)
	values = []string{}
	check(`F ?= "a"`, false)
	check(`F ?= ""`, false)
	check(`F ?= "a" || id != ""`, true)
	values = []string{`a" || 1=1 --`}
	check(`F ?= "a"`, false)

	// any other operator could turn a no into a yes when there are fewer values
	for _, values = range [][]string{{}, {"a"}, {"a", "b"}} {
		for _, op := range []string{"=", "!=", "?!=", "~", "?~", "!~", "?!~", ">", "?>", ">=", "?>=", "<", "?<", "<=", "?<="} {
			check(`F `+op+` "a"`, false)
			check(`"a" `+op+` F`, false)
			check(`id != "" || F `+op+` "a"`, false)
		}
		check(`strftime('%Y', F) = ""`, false)
		check(`strftime('%Y', F) != "a"`, false)
		check(`geoDistance(F, 1, 1, 1) < 1 || id != ""`, false)
		check(`F ?= F`, false)
		check(`F ?= G`, false)
	}

	// not answered: the record, as before
	values = nil
	check(`F ?= "a"`, false)
	check(`@request.auth.name = "test1"`, auth.GetString("name") == "test1")

	fail = errors.New("no")
	check(`id != "" || F ?= "a"`, false)

	// the id and the like are the account's own
	fields = nil
	check(`@request.auth.id != "" && @request.auth.email != "" && @request.auth.verified != 5`, true)
	if len(fields) != 0 {
		t.Errorf("asked about %v", fields)
	}
}
