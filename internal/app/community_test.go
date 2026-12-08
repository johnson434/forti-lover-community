package app

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/johnson434/forti-lover-community/internal/posts"
)

type testCommunityStore struct {
	posts.Samples
	records map[string]posts.Record
}

func (s *testCommunityStore) SavePost(_ context.Context, post posts.Post, _ bool) error {
	s.Samples = append(s.Samples, post)
	return nil
}
func (s *testCommunityStore) Records(_ context.Context, partition string) ([]posts.Record, error) {
	var records []posts.Record
	for _, record := range s.records {
		if record.Partition == partition {
			records = append(records, record)
		}
	}
	return records, nil
}
func (s *testCommunityStore) Record(_ context.Context, partition, id string) (posts.Record, bool, error) {
	record, ok := s.records[partition+"/"+id]
	return record, ok, nil
}
func (s *testCommunityStore) SaveRecord(_ context.Context, record posts.Record, create bool) error {
	key := record.Partition + "/" + record.ID
	if _, found := s.records[key]; found && create {
		return posts.ErrConflict
	}
	s.records[key] = record
	return nil
}

func TestDiscussionRoutes(t *testing.T) {
	samples, err := SamplePosts()
	if err != nil {
		t.Fatal(err)
	}
	store := &testCommunityStore{Samples: samples, records: make(map[string]posts.Record)}
	config := AuthConfig{ClientID: "test", ClientSecret: "test", BaseURL: "http://localhost:8080", SessionKey: strings.Repeat("a", 32)}
	handler, err := NewCommunityHandler(store, config)
	if err != nil {
		t.Fatal(err)
	}
	a, err := newAuth(config)
	if err != nil {
		t.Fatal(err)
	}
	if err := saveJSON(context.Background(), store, "profiles", "reader", member{Nickname: "테스트 회원"}, true); err != nil {
		t.Fatal(err)
	}
	claims, _ := json.Marshal(sessionClaims{Subject: "reader", Expires: time.Now().Add(time.Hour).Unix()})
	payload := base64.RawURLEncoding.EncodeToString(claims)
	cookie := &http.Cookie{Name: "fortilover_session", Value: payload + "." + a.sign("session", payload)}
	request := func(method, path string, form url.Values) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(form.Encode()))
		req.AddCookie(cookie)
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, req)
		return response
	}
	if got := request("GET", "/admin/posts", nil).Code; got != 403 {
		t.Fatalf("member access to editor: %d", got)
	}
	form := url.Values{"solution": {"fortigate"}, "slug": {"sizing-checklist"}, "action": {"comment"}, "body": {"테스트 댓글"}}
	if got := request("POST", "/community/comments", form).Code; got != 403 {
		t.Fatalf("missing CSRF: %d", got)
	}
	form.Set("csrf", a.sign("csrf", cookie.Value))
	if got := request("POST", "/community/comments", form).Code; got != 303 {
		t.Fatalf("create comment: %d", got)
	}
	records, _ := store.Records(context.Background(), discussionKey("fortigate", "sizing-checklist"))
	if len(records) != 1 {
		t.Fatalf("comments: %d", len(records))
	}
	form.Set("action", "recommend")
	form.Set("target", records[0].ID)
	for range 2 {
		if got := request("POST", "/community/comments", form).Code; got != 303 {
			t.Fatalf("recommend: %d", got)
		}
	}
	result := request("GET", "/solutions/fortigate/posts/sizing-checklist", nil)
	for _, expected := range []string{"베스트 댓글", "추천 1", "테스트 댓글", "테스트 회원"} {
		if !strings.Contains(result.Body.String(), expected) {
			t.Errorf("missing %q in HTTP %d", expected, result.Code)
		}
	}
	if got := request("POST", "/admin/posts/delete", form).Code; got != 403 {
		t.Fatalf("member delete: %d", got)
	}
	a.AdminSubjects = "reader"
	handler = buildHandler(store, &community{db: store, auth: a})
	if got := request("POST", "/admin/posts/delete", form).Code; got != 303 {
		t.Fatalf("admin delete: %d", got)
	}
	if got := request("GET", "/solutions/fortigate/posts/sizing-checklist", nil).Code; got != 404 {
		t.Fatalf("deleted post: %d", got)
	}

}

func TestLargeImageRoundTrip(t *testing.T) {
	store := &testCommunityStore{records: make(map[string]posts.Record)}
	c := &community{db: store}
	id := strings.Repeat("a", 64)
	data := make([]byte, maxPostImage)
	copy(data, "\x89PNG\r\n\x1a\n")
	data[len(data)-1] = 42
	if err := c.saveImage(t.Context(), id, data); err != nil {
		t.Fatal(err)
	}
	for _, record := range store.records {
		if len(record.Data) > imageChunkSize {
			t.Fatal("image record exceeds the chunk limit")
		}
	}
	r := httptest.NewRequest(http.MethodGet, "/media/"+id, nil)
	r.SetPathValue("id", id)
	w := httptest.NewRecorder()
	c.media(w, r)
	if w.Code != http.StatusOK || w.Body.String() != string(data) {
		t.Fatalf("image round trip: status %d, size %d", w.Code, w.Body.Len())
	}
}

func (s *testCommunityStore) DeletePost(_ context.Context, solution, slug string) error {
	for i, post := range s.Samples {
		if post.Solution == solution && post.Slug == slug {
			s.Samples = append(s.Samples[:i], s.Samples[i+1:]...)
			return nil
		}
	}
	return posts.ErrConflict
}
