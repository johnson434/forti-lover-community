package app

import (
	"bytes"
	"context"
	"embed"
	"html/template"
	"log"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/johnson434/forti-lover-community/internal/certification"
	"github.com/johnson434/forti-lover-community/internal/posts"
)

//go:embed templates/*.html static/site.css static/editor.js static/post-actions.js content/*/*.md
var files embed.FS

var pages = template.Must(template.New("site").Funcs(template.FuncMap{"commentAction": commentAction, "bodyLinks": bodyLinks, "sizingValue": formatSizingValue}).ParseFS(files, "templates/*.html"))

type page struct {
	Notices      []posts.Post
	PageLinks    []boardPageLink
	Community    communityPage
	Discussion   discussion
	LoginEnabled bool
	HeaderMember member
	Sizing       sizingPage
	Title        string
	View         string
	Solutions    []solution
	Solution     solution
	Categories   []category
	Category     string
	Posts        []posts.Post
	Post         posts.Post
	Body         []block
	Query        string
	Matches      []certification.Match
	MatchGroups  map[string][]certification.Match
}

func NewHandler(store posts.Store) http.Handler {
	return buildHandler(store, nil)
}

func buildHandler(store posts.Store, community *community) http.Handler {
	catalog, err := certification.LoadSnapshot()
	if err != nil {
		panic(err)
	}
	mux := http.NewServeMux()
	sizingRoutes(mux)
	if community != nil {
		community.routes(mux)
	}
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	mux.Handle("GET /static/site.css", http.FileServerFS(files))
	mux.Handle("GET /static/editor.js", http.FileServerFS(files))
	mux.Handle("GET /static/post-actions.js", http.FileServerFS(files))
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		render(w, r, page{Title: "홈", View: "home", Solutions: solutions, Category: r.URL.Query().Get("section")})
	})
	mux.HandleFunc("GET /solutions/{solution}", showSolution(store))
	mux.HandleFunc("GET /solutions/{solution}/posts/{post}", showPost(store, community))
	mux.HandleFunc("GET /tools/certifications", func(w http.ResponseWriter, r *http.Request) {
		query := strings.TrimSpace(r.URL.Query().Get("q"))
		matches := catalog.Search(query)
		groups := make(map[string][]certification.Match)
		for _, match := range matches {
			category := match.Record.Category()
			groups[category] = append(groups[category], match)
		}
		render(w, r, page{Title: "전파인증 조회", View: "certifications", Query: query, Matches: matches, MatchGroups: groups})
	})
	if community == nil {
		return mux
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := context.WithValue(r.Context(), headerCommunityKey{}, community)
		mux.ServeHTTP(w, r.WithContext(ctx))
	})
}

func showSolution(store posts.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		product, ok := findSolution(r.PathValue("solution"))
		if !ok {
			http.NotFound(w, r)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()
		all, err := store.List(ctx, product.Slug)
		if err != nil {
			log.Printf("list posts: %v", err)
			http.Error(w, "게시글을 불러오지 못했습니다.", http.StatusServiceUnavailable)
			return
		}

		selected := r.URL.Query().Get("category")
		query := strings.TrimSpace(r.URL.Query().Get("q"))
		needle := strings.ToLower(query)
		var entries []posts.Post
		for _, entry := range all {
			if entry.NoticeOrder > 0 {
				continue
			}
			if selected != "" && entry.Category != selected {
				continue
			}
			if needle != "" && !strings.Contains(strings.ToLower(entry.Title), needle) &&
				!strings.Contains(strings.ToLower(entry.Body), needle) {
				continue
			}
			entry.Label = categoryName(entry.Category)
			entries = append(entries, entry)
		}
		sort.Slice(entries, func(i, j int) bool {
			left, right := entries[i], entries[j]
			if left.CreatedAt != right.CreatedAt {
				return left.CreatedAt > right.CreatedAt
			}
			return left.Slug > right.Slug
		})
		entries, links := paginateBoard(entries, r.URL.Query())
		render(w, r, page{Title: product.Name, View: "solution", Solution: product, Categories: categories, Category: selected, Query: query, Posts: entries, Notices: boardNotices(all), PageLinks: links})
	}
}

func showPost(store posts.Store, community *community) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		product, ok := findSolution(r.PathValue("solution"))
		if !ok {
			http.NotFound(w, r)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()
		entry, found, err := store.Get(ctx, product.Slug, r.PathValue("post"))
		if err != nil {
			log.Printf("get post: %v", err)
			http.Error(w, "게시글을 불러오지 못했습니다.", http.StatusServiceUnavailable)
			return
		}
		if !found {
			http.NotFound(w, r)
			return
		}
		entry.Label = categoryName(entry.Category)
		all, err := store.List(ctx, product.Slug)
		if err != nil {
			log.Printf("load notices: %v", err)
			http.Error(w, "게시판 공지를 불러오지 못했습니다.", http.StatusServiceUnavailable)
			return
		}
		data := page{Title: entry.Title, View: "post", Solution: product, Post: entry, Body: articleBlocks(entry.Body), Notices: boardNotices(all)}
		if community != nil {
			w.Header().Set("Cache-Control", "private, no-store")
			data.Discussion, err = community.discussion(ctx, product.Slug, entry.Slug)
			if err == nil {
				data.Community.Member, err = community.member(r.WithContext(ctx))
				data.Community.CSRF = community.csrf(r)
			}
			if err != nil {
				log.Printf("load discussion: %v", err)
				data.Community.Error = "댓글을 불러오지 못했습니다."
			}
		}
		render(w, r, data)
	}
}

type headerCommunityKey struct{}

func render(w http.ResponseWriter, r *http.Request, data page) {
	if c, ok := r.Context().Value(headerCommunityKey{}).(*community); ok {
		data.LoginEnabled = true
		if c.auth.claims(r) != "" {
			w.Header().Set("Cache-Control", "private, no-store")
			data.HeaderMember = data.Community.Member
			if data.HeaderMember.ID == "" && data.View != "post" {
				ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
				defer cancel()
				data.HeaderMember, _ = c.member(r.WithContext(ctx))
			}
		}
	}
	var body bytes.Buffer
	if err := pages.ExecuteTemplate(&body, "layout", data); err != nil {
		log.Print(err)
		http.Error(w, "페이지를 불러오지 못했습니다.", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = body.WriteTo(w)
}

type recommendationView struct {
	Page    page
	Comment comment
}

func commentAction(data page, entry comment) recommendationView {
	return recommendationView{Page: data, Comment: entry}
}

func boardNotices(entries []posts.Post) []posts.Post {
	var notices []posts.Post
	for _, entry := range entries {
		if entry.NoticeOrder > 0 {
			notices = append(notices, entry)
		}
	}
	sort.Slice(notices, func(i, j int) bool {
		if notices[i].NoticeOrder == notices[j].NoticeOrder {
			return notices[i].Slug < notices[j].Slug
		}
		return notices[i].NoticeOrder < notices[j].NoticeOrder
	})
	return notices
}

type boardPageLink struct {
	Number  int
	URL     string
	Current bool
}

func paginateBoard(entries []posts.Post, query url.Values) ([]posts.Post, []boardPageLink) {
	const pageSize = 10
	total := (len(entries) + pageSize - 1) / pageSize
	if total <= 1 {
		return entries, nil
	}
	current, _ := strconv.Atoi(query.Get("page"))
	current = max(1, min(current, total))
	var links []boardPageLink
	params := url.Values{}
	for _, key := range []string{"category", "q"} {
		if value := query.Get(key); value != "" {
			params.Set(key, value)
		}
	}
	for number := 1; number <= total; number++ {
		params.Set("page", strconv.Itoa(number))
		links = append(links, boardPageLink{Number: number, URL: "?" + params.Encode(), Current: number == current})
	}
	start := (current - 1) * pageSize
	return entries[start:min(start+pageSize, len(entries))], links
}
