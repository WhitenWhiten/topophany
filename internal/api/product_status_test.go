package api

import (
	"strings"
	"testing"
	"time"

	"github.com/WhitenWhiten/topophany/internal/model"
	"github.com/WhitenWhiten/topophany/internal/secure"
)

func TestStatusRoleScopesProductsAndRejectsExpiry(t *testing.T) {
	s, _, _ := fixture(t)
	c := s.Config
	c.Applications = []model.Application{{ID: "published", Name: "Published"}, {ID: "unpublished", Name: "Other Product"}}
	c.Services[0].Application, c.Services[0].Environment = "published", "production"
	token, expired := strings.Repeat("f", 64), strings.Repeat("e", 64)
	a := s.Auth
	a.Tokens = append(a.Tokens,
		Principal{TokenSHA256: secure.Hash(token), Role: "status", Products: []string{"published"}, ExpiresAt: s.Now().Add(time.Hour)},
		Principal{TokenSHA256: secure.Hash(expired), Role: "status", Products: []string{"unpublished"}, ExpiresAt: s.Now()},
	)
	if err := ValidateAuth(a, c); err != nil {
		t.Fatal(err)
	}
	if err := s.Reload(c, a); err != nil {
		t.Fatal(err)
	}
	h := s.Handler()
	w := request(h, "GET", "/v1/status", token, "", nil)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"id":"published"`) || !strings.Contains(w.Body.String(), `"environment":"production"`) || strings.Contains(w.Body.String(), "unpublished") || strings.Contains(w.Body.String(), "topology") || strings.Contains(w.Body.String(), "dmit") {
		t.Fatal(w.Code, w.Body.String())
	}
	if w = request(h, "GET", "/v1/config", token, "", nil); w.Code != 403 {
		t.Fatal("status token could read topology", w.Code)
	}
	if w = request(h, "GET", "/v1/status", expired, "", nil); w.Code != 401 {
		t.Fatal("expired token accepted", w.Code)
	}
}
