package app

import (
	"context"
	"crypto/hmac"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/johnson434/forti-lover-community/internal/posts"
)

type community struct {
	db   posts.CommunityStore
	auth *auth
}

type member struct {
	ID, Nickname, Picture, Grade string
	Admin                        bool
}

type comment struct {
	ID, Parent, Body string
	Author           member
	Created          time.Time
	Score            int
}

type discussion struct {
	Enabled bool
	Roots   []comment
	Replies map[string][]comment
}

type communityPage struct {
	Member      member
	CSRF, Error string
	Editing     bool
}

var slugPattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)
var idPattern = regexp.MustCompile(`^[a-f0-9]{64}$`)

func NewCommunityHandler(store posts.Store, config AuthConfig) (http.Handler, error) {
	a, err := newAuth(config)
	if err != nil {
		return nil, err
	}
	if a == nil {
		return NewHandler(store), nil
	}
	db, ok := store.(posts.CommunityStore)
	if !ok {
		return nil, errors.New("login requires a persistent community store")
	}
	return buildHandler(store, &community{db: db, auth: a}), nil
}

func (c *community) routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /auth/login", c.auth.login)
	mux.HandleFunc("GET /auth/callback", c.callback)
	mux.HandleFunc("GET /community/profile", c.profile)
	mux.HandleFunc("POST /community/profile", c.profile)
	mux.HandleFunc("POST /auth/logout", c.logout)
	mux.HandleFunc("GET /admin/posts", c.editor)
	mux.HandleFunc("POST /admin/posts", c.editor)
	mux.HandleFunc("POST /admin/posts/delete", c.deletePost)
	mux.HandleFunc("POST /community/comments", c.interact)
	mux.HandleFunc("GET /media/{id}", c.media)
}

func saveJSON(ctx context.Context, db posts.CommunityStore, partition, id string, value any, create bool) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return db.SaveRecord(ctx, posts.Record{Partition: partition, ID: id, Data: data}, create)
}

func (c *community) callback(w http.ResponseWriter, r *http.Request) {
	user, err := c.auth.googleIdentity(w, r)
	if err != nil {
		http.Error(w, "Google 로그인에 실패했습니다. 다시 로그인하세요.", http.StatusBadRequest)
		return
	}
	name := strings.TrimSpace(user.Name)
	if name == "" || utf8.RuneCountInString(name) > 40 {
		name = "회원"
	}
	picture := user.Picture
	if !httpsURL(picture) {
		picture = ""
	}
	profile := member{ID: user.Subject, Nickname: name, Picture: picture}
	if err := saveJSON(r.Context(), c.db, "profiles", user.Subject, profile, true); err != nil && !errors.Is(err, posts.ErrConflict) {
		http.Error(w, "프로필 저장에 실패했습니다.", 503)
		return
	}
	const lifetime = 8 * time.Hour
	data, _ := json.Marshal(sessionClaims{Subject: user.Subject, Expires: time.Now().Add(lifetime).Unix()})
	payload := base64.RawURLEncoding.EncodeToString(data)
	c.auth.cookie(w, "fortilover_session", payload+"."+c.auth.sign("session", payload), int(lifetime.Seconds()))
	http.Redirect(w, r, "/community/profile", http.StatusSeeOther)
}

func httpsURL(value string) bool {
	u, err := url.Parse(value)
	return err == nil && u.Scheme == "https" && u.Host != "" && u.User == nil
}

func (c *community) member(r *http.Request) (member, error) {
	id := c.auth.claims(r)
	if id == "" {
		return member{}, nil
	}
	record, ok, err := c.db.Record(r.Context(), "profiles", id)
	if err != nil || !ok {
		return member{}, err
	}
	var m member
	if err := json.Unmarshal(record.Data, &m); err != nil {
		return member{}, err
	}
	m.ID, m.Admin, m.Grade = id, c.auth.admin(id), "회원"
	if m.Admin {
		m.Grade = "관리자"
	}
	return m, nil
}

func (c *community) require(w http.ResponseWriter, r *http.Request, admin bool) (member, bool) {
	w.Header().Set("Cache-Control", "no-store")
	m, err := c.member(r)
	if err != nil {
		http.Error(w, "프로필을 불러오지 못했습니다.", 503)
		return m, false
	}
	if m.ID == "" {
		if r.Method == "GET" {
			http.Redirect(w, r, "/auth/login", http.StatusSeeOther)
		} else {
			http.Error(w, "로그인이 필요합니다.", 401)
		}
		return m, false
	}
	if admin && !m.Admin {
		http.Error(w, "관리자만 글을 작성할 수 있습니다.", 403)
		return m, false
	}
	return m, true
}

func (c *community) csrf(r *http.Request) string {
	cookie, err := r.Cookie("fortilover_session")
	if err != nil {
		return ""
	}
	return c.auth.sign("csrf", cookie.Value)
}

func (c *community) checkForm(w http.ResponseWriter, r *http.Request, multipart bool) bool {
	limit := int64(420 << 10)
	if multipart {
		limit = maxPostImage + 128<<10
	}
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	var err error
	if multipart {
		err = r.ParseMultipartForm(limit)
	} else {
		err = r.ParseForm()
	}
	if err != nil {
		http.Error(w, "입력 형식 또는 크기를 확인하세요.", 400)
		return false
	}
	if !hmac.Equal([]byte(r.PostFormValue("csrf")), []byte(c.csrf(r))) {
		http.Error(w, "잘못된 요청입니다.", 403)
		return false
	}
	return true
}

func (c *community) logout(w http.ResponseWriter, r *http.Request) {
	if _, ok := c.require(w, r, false); !ok || !c.checkForm(w, r, false) {
		return
	}
	c.auth.cookie(w, "fortilover_session", "", -1)
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (c *community) profile(w http.ResponseWriter, r *http.Request) {
	m, ok := c.require(w, r, false)
	if !ok {
		return
	}
	if r.Method == "POST" {
		if !c.checkForm(w, r, false) {
			return
		}
		name := strings.TrimSpace(r.PostFormValue("nickname"))
		picture := strings.TrimSpace(r.PostFormValue("picture"))
		if name == "" || utf8.RuneCountInString(name) > 40 || len(picture) > 1024 || (picture != "" && !httpsURL(picture)) {
			http.Error(w, "닉네임 1~40자와 HTTPS 사진 주소를 입력하세요.", 400)
			return
		}
		m.Nickname, m.Picture = name, picture
		if err := saveJSON(r.Context(), c.db, "profiles", m.ID, m, false); err != nil {
			http.Error(w, "프로필을 저장하지 못했습니다.", 503)
			return
		}
		http.Redirect(w, r, "/community/profile", http.StatusSeeOther)
		return
	}
	render(w, r, page{Title: "프로필", View: "profile", Community: communityPage{Member: m, CSRF: c.csrf(r)}})
}

func (c *community) editor(w http.ResponseWriter, r *http.Request) {
	m, ok := c.require(w, r, true)
	if !ok {
		return
	}
	data := page{Title: "글 작성", View: "editor", Solutions: solutions, Categories: categories,
		Community: communityPage{Member: m, CSRF: c.csrf(r)}}
	if r.Method == "GET" {
		solution, slug := r.URL.Query().Get("solution"), r.URL.Query().Get("slug")
		data.Post.Solution = solution
		if slug != "" {
			post, found, err := c.db.Get(r.Context(), solution, slug)
			if err != nil {
				http.Error(w, "글을 불러오지 못했습니다.", 503)
				return
			}
			if _, valid := findSolution(solution); !found || !valid {
				http.NotFound(w, r)
				return
			}
			data.Post, data.Community.Editing, data.Title = post, true, "글 수정"
		}
		render(w, r, data)
		return
	}
	if !c.checkForm(w, r, true) {
		return
	}
	defer r.MultipartForm.RemoveAll()
	input := func(key string) string { return strings.TrimSpace(r.PostFormValue(key)) }
	entry := posts.Post{Solution: input("solution"), Slug: input("slug"), Title: input("title"), Category: input("category"),
		Summary: input("summary"), Body: input("body")}
	if order := input("notice_order"); order != "" {
		var err error
		entry.NoticeOrder, err = strconv.Atoi(order)
		if err != nil || entry.NoticeOrder < 0 || entry.NoticeOrder > 9999 {
			http.Error(w, "공지 순서는 0~9999 사이의 정수로 입력하세요.", 400)
			return
		}
	}
	create := input("editing") != "yes"
	if create {
		entry.Slug = randomID()
		entry.CreatedAt = time.Now().UnixNano()
	}
	_, valid := findSolution(entry.Solution)
	if !valid || !slugPattern.MatchString(entry.Slug) || len(entry.Slug) > 80 || entry.Title == "" || len(entry.Title) > 400 ||
		entry.Body == "" || len(entry.Body) > 96<<10 || len(entry.Summary) > 1000 ||
		(entry.Category != "sizing" && entry.Category != "guides" && entry.Category != "issues") {
		http.Error(w, "게시판, 분류, 제목과 본문을 확인하세요.", 400)
		return
	}
	if !create {
		previous, found, err := c.db.Get(r.Context(), entry.Solution, entry.Slug)
		if err != nil {
			http.Error(w, "글을 불러오지 못했습니다.", 503)
			return
		}
		if !found {
			http.NotFound(w, r)
			return
		}
		entry.ReferenceURL = previous.ReferenceURL
		entry.CreatedAt = previous.CreatedAt
	}

	file, _, err := r.FormFile("image")
	if err == nil {
		defer file.Close()
		image, err := io.ReadAll(io.LimitReader(file, maxPostImage+1))
		if err != nil || len(image) > maxPostImage || !validImage(image) {
			http.Error(w, "PNG, JPEG, GIF, WebP 이미지(최대 1 MiB)를 선택하세요.", 400)
			return
		}
		id := randomID()
		if err := c.saveImage(r.Context(), id, image); err != nil {
			http.Error(w, "이미지 저장에 실패했습니다.", 503)
			return
		}
		markdown := "![첨부 이미지](/media/" + id + ")"
		marker := "![첨부 이미지](attachment:preview)"
		if strings.Contains(entry.Body, marker) {
			entry.Body = strings.ReplaceAll(entry.Body, marker, markdown)
		} else {
			entry.Body += "\n\n" + markdown
		}
	} else if !errors.Is(err, http.ErrMissingFile) {
		http.Error(w, "이미지 파일을 읽지 못했습니다.", 400)
		return
	}
	if err := c.db.SavePost(r.Context(), entry, create); err != nil {
		if errors.Is(err, posts.ErrConflict) {
			http.Error(w, "주소 ID가 이미 있거나 수정할 글을 찾지 못했습니다.", 409)
			return
		}
		http.Error(w, "글 저장에 실패했습니다.", 503)
		return
	}
	http.Redirect(w, r, postURL(entry.Solution, entry.Slug), http.StatusSeeOther)
}

func postURL(solution, slug string) string {
	return "/solutions/" + url.PathEscape(solution) + "/posts/" + url.PathEscape(slug)
}

func validImage(image []byte) bool {
	switch http.DetectContentType(image) {
	case "image/png", "image/jpeg", "image/gif", "image/webp":
		return true
	}
	return false
}

func (c *community) media(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !idPattern.MatchString(id) {
		http.NotFound(w, r)
		return
	}
	record, found, err := c.db.Record(r.Context(), "images", id)
	if err != nil {
		http.Error(w, "이미지를 불러오지 못했습니다.", 503)
		return
	}
	if !found {
		http.NotFound(w, r)
		return
	}
	data := record.Data
	if len(data) == 4 {
		size := int(binary.BigEndian.Uint32(data))
		data, err = c.loadImage(r.Context(), id, size)
		if err != nil {
			http.Error(w, "이미지를 불러오지 못했습니다.", 503)
			return
		}
	}
	if !validImage(data) {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", http.DetectContentType(data))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	_, _ = w.Write(data)
}

func discussionKey(solution, slug string) string { return "comments#" + solution + "#" + slug }

func (c *community) interact(w http.ResponseWriter, r *http.Request) {
	m, ok := c.require(w, r, false)
	if !ok || !c.checkForm(w, r, false) {
		return
	}
	solution, slug := r.PostFormValue("solution"), r.PostFormValue("slug")
	_, valid := findSolution(solution)
	if !valid || !slugPattern.MatchString(slug) {
		http.NotFound(w, r)
		return
	}
	_, found, err := c.db.Get(r.Context(), solution, slug)
	if err != nil {
		http.Error(w, "글을 확인하지 못했습니다.", 503)
		return
	}
	if !found {
		http.NotFound(w, r)
		return
	}
	key := discussionKey(solution, slug)
	target := r.PostFormValue("target")
	var parent comment
	if target != "" {
		if !idPattern.MatchString(target) {
			http.NotFound(w, r)
			return
		}
		record, found, err := c.db.Record(r.Context(), key, target)
		if err != nil {
			http.Error(w, "댓글을 확인하지 못했습니다.", 503)
			return
		}
		if !found || json.Unmarshal(record.Data, &parent) != nil {
			http.NotFound(w, r)
			return
		}
	}
	switch r.PostFormValue("action") {
	case "recommend":
		if target == "" {
			http.Error(w, "추천할 댓글을 선택하세요.", 400)
			return
		}
		err = saveJSON(r.Context(), c.db, key, "vote#"+target+"#"+m.ID, target, true)
		if errors.Is(err, posts.ErrConflict) {
			err = nil
		}
	case "comment":
		body := strings.TrimSpace(r.PostFormValue("body"))
		if body == "" || len(body) > 8000 || parent.Parent != "" {
			http.Error(w, "댓글 내용을 확인하세요. 답글은 한 단계까지 작성할 수 있습니다.", 400)
			return
		}
		entry := comment{ID: randomID(), Parent: target, Body: body, Author: m, Created: time.Now().UTC()}
		err = saveJSON(r.Context(), c.db, key, entry.ID, entry, true)
	default:
		http.Error(w, "잘못된 요청입니다.", 400)
		return
	}
	if err != nil {
		http.Error(w, "댓글 작업을 저장하지 못했습니다.", 503)
		return
	}
	http.Redirect(w, r, postURL(solution, slug)+"#comments", http.StatusSeeOther)
}

func (c *community) discussion(ctx context.Context, solution, slug string) (discussion, error) {
	records, err := c.db.Records(ctx, discussionKey(solution, slug))
	if err != nil {
		return discussion{}, err
	}
	result := discussion{Enabled: true, Replies: make(map[string][]comment)}
	scores := make(map[string]int)
	var comments []comment
	for _, record := range records {
		if vote, ok := strings.CutPrefix(record.ID, "vote#"); ok {
			target, _, _ := strings.Cut(vote, "#")
			scores[target]++
			continue
		}
		var entry comment
		if err := json.Unmarshal(record.Data, &entry); err != nil {
			return discussion{}, err
		}
		comments = append(comments, entry)
	}
	sort.SliceStable(comments, func(i, j int) bool { return comments[i].Created.Before(comments[j].Created) })
	for _, entry := range comments {
		entry.Score = scores[entry.ID]
		if entry.Parent == "" {
			result.Roots = append(result.Roots, entry)
		} else {
			result.Replies[entry.Parent] = append(result.Replies[entry.Parent], entry)
		}
	}
	sort.SliceStable(result.Roots, func(i, j int) bool { return result.Roots[i].Score > result.Roots[j].Score })
	return result, nil
}

const maxPostImage = 1 << 20
const imageChunkSize = 300 << 10

func (c *community) saveImage(ctx context.Context, id string, data []byte) error {
	if len(data) <= imageChunkSize {
		return c.db.SaveRecord(ctx, posts.Record{Partition: "images", ID: id, Data: data}, true)
	}
	for i := 0; i < len(data); i += imageChunkSize {
		record := posts.Record{Partition: "image#" + id, ID: strconv.Itoa(i), Data: data[i:min(i+imageChunkSize, len(data))]}
		if err := c.db.SaveRecord(ctx, record, true); err != nil {
			return err
		}
	}
	size := binary.BigEndian.AppendUint32(nil, uint32(len(data)))
	return c.db.SaveRecord(ctx, posts.Record{Partition: "images", ID: id, Data: size}, true)
}

func (c *community) loadImage(ctx context.Context, id string, size int) ([]byte, error) {
	if size <= imageChunkSize || size > maxPostImage {
		return nil, errors.New("invalid image size")
	}
	data := make([]byte, 0, size)
	for i := 0; i < size; i += imageChunkSize {
		chunk, found, err := c.db.Record(ctx, "image#"+id, strconv.Itoa(i))
		if err != nil {
			return nil, err
		}
		if !found || len(chunk.Data) != min(imageChunkSize, size-i) {
			return nil, errors.New("missing or invalid image chunk")
		}
		data = append(data, chunk.Data...)
	}
	return data, nil
}

func (c *community) deletePost(w http.ResponseWriter, r *http.Request) {
	if _, ok := c.require(w, r, true); !ok || !c.checkForm(w, r, false) {
		return
	}
	solution, slug := r.PostFormValue("solution"), r.PostFormValue("slug")
	if _, ok := findSolution(solution); !ok || len(slug) > 80 || !slugPattern.MatchString(slug) {
		http.NotFound(w, r)
		return
	}
	if err := c.db.DeletePost(r.Context(), solution, slug); err != nil {
		if errors.Is(err, posts.ErrConflict) {
			http.NotFound(w, r)
		} else {
			http.Error(w, "글을 삭제하지 못했습니다.", http.StatusServiceUnavailable)
		}
		return
	}
	http.Redirect(w, r, "/solutions/"+url.PathEscape(solution), http.StatusSeeOther)
}
