package auth

import "net/http"

const JWTCookieName = "jwt"

type CookieManager struct {
	secure        bool
	domain        string
	expirationSec int
}

func NewCookieManager(secure bool, domain string, expirationMs int64) *CookieManager {
	return &CookieManager{
		secure:        secure,
		domain:        domain,
		expirationSec: int(expirationMs / 1000),
	}
}

func (c *CookieManager) SetJWTCookie(w http.ResponseWriter, token string) {
	cookie := &http.Cookie{
		Name:     JWTCookieName,
		Value:    token,
		Path:     "/",
		MaxAge:   c.expirationSec,
		HttpOnly: true,
		Secure:   c.secure,
		SameSite: http.SameSiteLaxMode,
	}
	if c.domain != "" {
		cookie.Domain = c.domain
	}
	http.SetCookie(w, cookie)
}

func (c *CookieManager) ClearJWTCookie(w http.ResponseWriter) {
	cookie := &http.Cookie{
		Name:     JWTCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   c.secure,
		SameSite: http.SameSiteLaxMode,
	}
	if c.domain != "" {
		cookie.Domain = c.domain
	}
	http.SetCookie(w, cookie)
}
