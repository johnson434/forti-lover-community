package app

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type AuthConfig struct {
	ClientID, ClientSecret, BaseURL, SessionKey, AdminSubjects string
}

type identity struct {
	Subject string `json:"sub"`
	Name    string `json:"name"`
	Picture string `json:"picture"`
}

type sessionClaims struct {
	Subject string
	Expires int64
}

type auth struct {
	AuthConfig
	origin string
	secure bool
}

func newAuth(config AuthConfig) (*auth, error) {
	if config == (AuthConfig{}) {
		return nil, nil
	}
	address, err := url.Parse(config.BaseURL)
	if err != nil || address.Host == "" || address.User != nil || address.RawQuery != "" ||
		address.Fragment != "" || (address.Path != "" && address.Path != "/") ||
		(address.Scheme != "https" && !(address.Scheme == "http" && address.Hostname() == "localhost")) ||
		len(config.SessionKey) < 32 || config.ClientID == "" || config.ClientSecret == "" {
		return nil, errors.New("invalid Google login configuration")
	}
	return &auth{AuthConfig: config, origin: address.Scheme + "://" + address.Host, secure: address.Scheme == "https"}, nil
}

func randomID() string {
	var data [32]byte
	_, _ = rand.Read(data[:])
	return hex.EncodeToString(data[:])
}

func (a *auth) sign(purpose, value string) string {
	mac := hmac.New(sha256.New, []byte(a.SessionKey))
	mac.Write([]byte(purpose + ":" + value))
	return hex.EncodeToString(mac.Sum(nil))
}

func (a *auth) cookie(w http.ResponseWriter, name, value string, seconds int) {
	http.SetCookie(w, &http.Cookie{Name: name, Value: value, Path: "/", HttpOnly: true,
		Secure: a.secure, SameSite: http.SameSiteLaxMode, MaxAge: seconds})
}

func (a *auth) admin(subject string) bool {
	for _, allowed := range strings.Split(a.AdminSubjects, ",") {
		if subject != "" && subject == strings.TrimSpace(allowed) {
			return true
		}
	}
	return false
}

func (a *auth) claims(r *http.Request) string {
	cookie, err := r.Cookie("fortilover_session")
	if err != nil {
		return ""
	}
	payload, signature, ok := strings.Cut(cookie.Value, ".")
	if !ok || !hmac.Equal([]byte(signature), []byte(a.sign("session", payload))) {
		return ""
	}
	data, err := base64.RawURLEncoding.DecodeString(payload)
	var claims sessionClaims
	if err != nil || json.Unmarshal(data, &claims) != nil || claims.Expires <= time.Now().Unix() {
		return ""
	}
	return claims.Subject
}

func (a *auth) login(w http.ResponseWriter, r *http.Request) {
	state, verifier := randomID(), randomID()
	challenge := sha256.Sum256([]byte(verifier))
	value := state + "." + verifier
	a.cookie(w, "fortilover_login", value+"."+a.sign("login", value), 600)
	query := url.Values{
		"client_id": {a.ClientID}, "redirect_uri": {a.origin + "/auth/callback"},
		"response_type": {"code"}, "scope": {"openid profile"}, "state": {state},
		"code_challenge": {base64.RawURLEncoding.EncodeToString(challenge[:])}, "code_challenge_method": {"S256"},
	}
	http.Redirect(w, r, "https://accounts.google.com/o/oauth2/v2/auth?"+query.Encode(), http.StatusSeeOther)
}

func (a *auth) googleIdentity(w http.ResponseWriter, r *http.Request) (identity, error) {
	cookie, err := r.Cookie("fortilover_login")
	a.cookie(w, "fortilover_login", "", -1)
	if err != nil {
		return identity{}, err
	}
	pieces := strings.Split(cookie.Value, ".")
	if len(pieces) != 3 || !hmac.Equal([]byte(pieces[0]), []byte(r.URL.Query().Get("state"))) ||
		!hmac.Equal([]byte(pieces[2]), []byte(a.sign("login", pieces[0]+"."+pieces[1]))) {
		return identity{}, errors.New("invalid login state")
	}
	code := r.URL.Query().Get("code")
	if code == "" {
		return identity{}, errors.New("missing authorization code")
	}
	form := url.Values{"client_id": {a.ClientID}, "client_secret": {a.ClientSecret}, "code": {code},
		"code_verifier": {pieces[1]}, "grant_type": {"authorization_code"}, "redirect_uri": {a.origin + "/auth/callback"}}
	client := &http.Client{Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, err := http.NewRequestWithContext(r.Context(), "POST", "https://oauth2.googleapis.com/token", strings.NewReader(form.Encode()))
	if err != nil {
		return identity{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	var token struct {
		AccessToken string `json:"access_token"`
	}
	if err := readGoogle(client, req, &token); err != nil || token.AccessToken == "" {
		return identity{}, errors.New("Google token exchange failed")
	}
	req, err = http.NewRequestWithContext(r.Context(), "GET", "https://openidconnect.googleapis.com/v1/userinfo", nil)
	if err != nil {
		return identity{}, err
	}
	req.Header.Set("Authorization", "Bearer "+token.AccessToken)
	var user identity
	if err := readGoogle(client, req, &user); err != nil || user.Subject == "" || len(user.Subject) > 255 || strings.Contains(user.Subject, "#") {
		return identity{}, errors.New("Google profile request failed")
	}
	return user, nil
}

func readGoogle(client *http.Client, req *http.Request, target any) error {
	response, err := client.Do(req)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return errors.New("Google returned an error")
	}
	return json.NewDecoder(io.LimitReader(response.Body, 64<<10)).Decode(target)
}
