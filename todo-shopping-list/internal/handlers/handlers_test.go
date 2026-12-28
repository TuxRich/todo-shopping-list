package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"todo-app/internal/database"
)

type app struct {
	*testing.T
	router http.Handler
}

// newApp starts the app on an empty database with one todo list, one shopping
// list, one category and one tag, all with ID 1, plus a second shopping list.
func newApp(t *testing.T) app {
	db, err := database.New(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	a := app{t, NewRouter(db)}
	a.api("POST", "todo-lists", `{"name":"Jobs"}`, 201)
	a.api("POST", "shopping-lists", `{"name":"Food"}`, 201)
	a.api("POST", "shopping-lists", `{"name":"Party"}`, 201)
	a.api("POST", "categories", `{"name":"Dairy"}`, 201)
	a.api("POST", "tags", `{"name":"Urgent"}`, 201)
	return a
}

func (a app) send(method, path, contentType, body string, wantStatus int) string {
	a.Helper()
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Header.Set("Content-Type", contentType)
	w := httptest.NewRecorder()
	a.router.ServeHTTP(w, r)
	if w.Code != wantStatus {
		a.Fatalf("%s %s %s: status %d, want %d: %s", method, path, body, w.Code, wantStatus, w.Body)
	}
	return w.Body.String()
}

func (a app) form(method, path, body string, wantStatus int) string {
	a.Helper()
	return a.send(method, path, "application/x-www-form-urlencoded", body, wantStatus)
}

// api calls the JSON API and returns the decoded object, or nil for a list.
func (a app) api(method, path, body string, wantStatus int) map[string]any {
	a.Helper()
	var obj map[string]any
	json.Unmarshal([]byte(a.send(method, "/api/v1/"+path, "application/json", body, wantStatus)), &obj)
	return obj
}

// want checks fields of a decoded object; tags are compared by how many.
func (a app) want(obj map[string]any, fields map[string]any) {
	a.Helper()
	for k, want := range fields {
		got := obj[k]
		if k == "tags" {
			tags, _ := got.([]any)
			got = len(tags)
		}
		if n, ok := got.(float64); ok {
			got = int(n)
		}
		if got != want {
			a.Errorf("%s = %v, want %v", k, got, want)
		}
	}
}

func TestTodoItemCreateAndUpdate(t *testing.T) {
	a := newApp(t)
	want := map[string]any{"title": "A", "status": "todo", "deadline": "2026-12-31", "tags": 1}
	a.want(a.api("POST", "todo-lists/1/items", `{"title":"A","deadline":"2026-12-31T10:00:00Z","tag_ids":[1,1]}`, 201), want)
	a.want(a.api("GET", "todo-items/1", "", 200), want)
	a.api("POST", "todo-lists/1/items", `{"title":"B","deadline":"soon"}`, 400)

	// Tags that were not saved must not be reported as if they were.
	a.want(a.api("POST", "todo-lists/1/items", `{"title":"B","tags":[{"id":1}]}`, 201), map[string]any{"tags": 0})

	want["title"], want["status"] = "A2", "done"
	a.want(a.api("PUT", "todo-items/1", `{"title":"A2","completed":true}`, 200), want)
	a.want(a.api("PUT", "todo-items/1", `{"tag_ids":[]}`, 200), map[string]any{"title": "A2", "tags": 0})

	counts := map[string]any{"item_count": 2, "done_count": 1}
	a.want(a.api("GET", "todo-lists/1", "", 200), counts)
	a.want(a.api("PUT", "todo-lists/1", `{"name":"Jobs2"}`, 200), counts)
}

func TestTickingTwiceStaysTicked(t *testing.T) {
	a := newApp(t)
	a.api("POST", "todo-lists/1/items", `{"title":"A"}`, 201)
	a.api("POST", "shopping-lists/1/items", `{"name":"Milk"}`, 201)
	for range 2 {
		a.form("POST", "/todos/items/1/status", "status=done", 200)
		a.form("POST", "/shopping/items/1/purchased", "purchased=true", 200)
		a.want(a.api("GET", "todo-items/1", "", 200), map[string]any{"status": "done", "completed": true})
		a.want(a.api("GET", "shopping-items/1", "", 200), map[string]any{"purchased": true})
	}
	a.want(a.api("GET", "shopping-lists/1", "", 200), map[string]any{"item_count": 1, "done_count": 1})
	a.form("POST", "/shopping/items/1/purchased", "purchased=false", 200)
	a.want(a.api("GET", "shopping-items/1", "", 200), map[string]any{"purchased": false})
}

func TestReAddShoppingItem(t *testing.T) {
	a := newApp(t)
	a.form("POST", "/shopping/1/items", "name=Milk&quantity=5&unit=L", 200)
	item := func(id string, fields map[string]any) {
		t.Helper()
		a.want(a.api("GET", "shopping-items/"+id, "", 200), fields)
	}

	// Still to buy: typing just the name changes nothing.
	a.form("POST", "/shopping/1/items", "name=milk&quantity=1&unit=", 200)
	item("1", map[string]any{"name": "Milk", "quantity": 5, "unit": "L"})
	a.form("POST", "/shopping/1/items", "name=Milk&quantity=3&unit=", 200)
	item("1", map[string]any{"quantity": 3, "unit": "L"})

	// The API can tell a quantity of 1 from none, and takes a category and tags.
	a.want(a.api("POST", "shopping-lists/1/items", `{"name":"Milk","category_id":1,"tag_ids":[1]}`, 200),
		map[string]any{"quantity": 3, "category_id": 1, "tags": 1})
	a.want(a.api("POST", "shopping-lists/1/items", `{"name":"Milk","quantity":1}`, 200),
		map[string]any{"quantity": 1, "category_id": 1, "tags": 1})

	// Bought before: it starts again from 1.
	a.api("PUT", "shopping-items/1", `{"quantity":4,"purchased":true}`, 200)
	a.form("POST", "/shopping/1/items", "name=Milk&quantity=1", 200)
	item("1", map[string]any{"quantity": 1, "unit": "L", "purchased": false})

	// On another list, the remembered category is used and nothing is forgotten.
	a.form("POST", "/shopping/2/items", "name=Milk&quantity=1&unit=", 200)
	item("2", map[string]any{"category_id": 1})
	var history []map[string]any
	json.Unmarshal([]byte(a.send("GET", "/api/v1/shopping-history?q=milk", "", "", 200)), &history)
	if len(history) != 1 {
		t.Fatalf("history has %d entries for milk, want 1", len(history))
	}
	a.want(history[0], map[string]any{"unit": "L", "category_id": 1})
}

func TestAccentedNamesMatch(t *testing.T) {
	a := newApp(t)
	a.api("POST", "shopping-lists/1/items", `{"name":"Äpfel","quantity":3}`, 201)
	a.want(a.api("POST", "shopping-lists/1/items", `{"name":"äpfel","quantity":5}`, 200), map[string]any{"name": "Äpfel", "quantity": 5})
	for _, q := range []string{"%C3%84pf", "%C3%A4pf", "PFEL"} {
		var history []map[string]any
		json.Unmarshal([]byte(a.send("GET", "/api/v1/shopping-history?q="+q, "", "", 200)), &history)
		if len(history) != 1 {
			t.Fatalf("search %s found %d entries, want 1", q, len(history))
		}
		a.want(history[0], map[string]any{"default_quantity": 5, "use_count": 2})
	}
}

func TestRenameToExistingNameIsRefused(t *testing.T) {
	a := newApp(t)
	a.api("POST", "shopping-lists/1/items", `{"name":"Milk"}`, 201)
	a.api("POST", "shopping-lists/1/items", `{"name":"Oat"}`, 201)
	a.api("PUT", "shopping-items/2", `{"name":"milk"}`, 409)
	a.form("PUT", "/shopping/items/2", "name=Milk&quantity=1", 409)
	a.api("PUT", "shopping-items/1", `{"name":"MILK"}`, 200)
}

func TestUnknownIDs(t *testing.T) {
	a := newApp(t)
	for _, kind := range []string{"todo", "shopping"} {
		a.api("GET", kind+"-lists/99", "", 404)
		a.api("GET", kind+"-items/99", "", 404)
		a.api("GET", kind+"-lists/99/items", "", 404)
		a.api("POST", kind+"-lists/99/items", `{"title":"A","name":"A"}`, 404)
		a.api("POST", kind+"-lists/1/items", `{"title":"A","name":"A","tag_ids":[99]}`, 400)
		a.api("PUT", kind+"-lists/1", `{"category_id":99}`, 400)
		// The failed create must not have left an item behind.
		a.want(a.api("GET", kind+"-lists/1", "", 200), map[string]any{"item_count": 0})
	}
	a.form("POST", "/todos/99/items", "title=A", 404)
	a.form("POST", "/shopping/99/items", "name=A", 404)
}

func TestOversizedBodyIsRefused(t *testing.T) {
	a := newApp(t)
	a.api("POST", "todo-lists", `{"name":"`+strings.Repeat("x", 2<<20)+`"}`, 400)
}
