package tests

import (
	"strings"
	"testing"

	"app/internal/core/identity"
	"app/internal/core/testkit"
	"app/internal/modules/zzitems"
	"app/internal/modules/zzitems/types"
)

func TestAddChangeDelete(t *testing.T) {
	kit := testkit.Start(t, zzitems.Module())
	var first, second types.ZzItem
	kit.Call("POST", "/api/zz-items", types.Draft{Title: "  First ", Details: "Some text"}, 200, &first)
	kit.Call("POST", "/api/zz-items", types.Draft{Title: "Second"}, 200, &second)
	if first.Title != "First" || first.ID == "" || first.ID == second.ID {
		t.Fatalf("got %+v and %+v", first, second)
	}
	kit.Call("PUT", "/api/zz-items/"+first.ID, types.Draft{Title: "Changed"}, 200, nil)
	var list []types.ZzItem
	kit.Call("GET", "/api/zz-items", nil, 200, &list)
	if len(list) != 2 || list[0].Title != "Second" || list[1].Title != "Changed" || list[1].Details != "" || !list[1].CreatedAt.Equal(first.CreatedAt) {
		t.Fatalf("got %+v", list)
	}
	kit.Call("DELETE", "/api/zz-items/"+first.ID, nil, 200, nil)
	kit.Call("GET", "/api/zz-items/"+first.ID, nil, 404, nil)
}

// A device sends it again when it never heard the answer.
func TestTheSameOneSentTwiceIsSavedOnce(t *testing.T) {
	kit := testkit.Start(t, zzitems.Module())
	added := types.New{ID: identity.New(), Draft: types.Draft{Title: "Once"}}
	kit.Call("POST", "/api/zz-items", added, 200, nil)
	kit.Call("PUT", "/api/zz-items/"+added.ID, types.Draft{Title: "Changed since"}, 200, nil)
	kit.Call("POST", "/api/zz-items", added, 200, nil)
	var list []types.ZzItem
	kit.Call("GET", "/api/zz-items", nil, 200, &list)
	if len(list) != 1 || list[0].Title != "Changed since" {
		t.Fatalf("got %+v", list)
	}
	kit.Call("POST", "/api/zz-items", types.New{ID: "../etc", Draft: types.Draft{Title: "x"}}, 400, nil)
}

func TestWhatCannotBeSaved(t *testing.T) {
	kit := testkit.Start(t, zzitems.Module())
	kit.Call("POST", "/api/zz-items", types.Draft{Title: "   "}, 400, nil)
	kit.Call("POST", "/api/zz-items", types.Draft{Title: strings.Repeat("x", 201)}, 400, nil)
	kit.Call("POST", "/api/zz-items", map[string]string{"title": "x", "unknown": "y"}, 400, nil)
	kit.Call("PUT", "/api/zz-items/missing", types.Draft{Title: "x"}, 404, nil)
}
