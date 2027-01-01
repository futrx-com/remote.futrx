package service

import (
	"net/url"
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/modules/auth"
	"github.com/futrx-com/remote.futrx.com/internal/modules/vault"
)

// cookiesForSite returns a request's Cookie header as the site may get it:
// without Remote's own sign-in cookies, and with the names the site chose. A
// cookie with a placeholder is a login for the site, whatever its name is.
func cookiesForSite(header []string, fill substitution) []string {
	var kept []string
	for _, cookie := range cookies(header) {
		if ownCookie(cookieName(cookie)) && !fill.inHeaders([]string{cookie}) {
			continue
		}
		if rest, renamed := strings.CutPrefix(cookie, vault.RenamedHostCookie); renamed {
			cookie = vault.HostCookie + rest
		}
		kept = append(kept, cookie)
	}
	if len(kept) == 0 {
		return nil
	}
	return []string{strings.Join(kept, "; ")}
}

// cookieForAgent ties a cookie that secret's site set to the secret's gateway
// address. Every secret's address is on the same host, so a cookie tied only
// to the host would go to other sites as well. It is not ok when the cookie is
// for a part of the site that the address does not reach.
func cookieForAgent(cookie string, secret vault.Secret, requested *url.URL, address string) (tied string, ok bool) {
	site, err := url.Parse(secret.BaseURL)
	if err != nil {
		return "", false
	}
	gateway, err := url.Parse(address)
	if err != nil {
		return "", false
	}
	// Without a path of its own a cookie is for the folder of the request.
	folder := requested.EscapedPath()
	folder = folder[:max(0, strings.LastIndex(folder, "/"))]
	parts, path := strings.Split(cookie, ";"), folder
	kept := parts[:1:1]
	for _, attribute := range parts[1:] {
		name, value, _ := strings.Cut(attribute, "=")
		switch strings.ToLower(strings.TrimSpace(name)) {
		case "domain":
		case "path":
			if path = strings.TrimSpace(value); !strings.HasPrefix(path, "/") {
				path = folder
			}
		default:
			kept = append(kept, attribute)
		}
	}
	base, path, below := site.EscapedPath(), strings.TrimSuffix(path, "/"), ""
	switch {
	case strings.HasPrefix(base+"/", path+"/"):
	case strings.HasPrefix(path, base+"/"):
		below = path[len(base):]
	default:
		return "", false
	}
	if rest, host := strings.CutPrefix(strings.TrimSpace(kept[0]), vault.HostCookie); host {
		kept[0] = vault.RenamedHostCookie + rest
	}
	return strings.Join(kept, ";") + "; Path=" + gateway.EscapedPath() + below, true
}

// hasLoginCookie reports whether a Cookie header may hold a login: any cookie
// but those that Cloudflare and Amazon's load balancers add to every answer.
func hasLoginCookie(header []string) bool {
	for _, cookie := range cookies(header) {
		switch cookieName(cookie) {
		case "__cf_bm", "_cfuvid", "__cflb", "AWSALB", "AWSALBCORS":
		default:
			return true
		}
	}
	return false
}

// ownCookie reports whether name is that of a cookie people sign in to Remote
// with.
func ownCookie(name string) bool {
	switch name {
	case auth.SessionCookieName, auth.PendingTwoFactorCookieName, auth.StateCookieName, auth.AppleStateCookie:
		return true
	}
	return false
}

// cookies returns the single cookies of a Cookie header.
func cookies(header []string) []string {
	var single []string
	for _, cookie := range strings.Split(strings.Join(header, ";"), ";") {
		if cookie = strings.TrimSpace(cookie); cookie != "" {
			single = append(single, cookie)
		}
	}
	return single
}

// cookieName returns the name of a single cookie.
func cookieName(cookie string) string {
	name, _, _ := strings.Cut(cookie, "=")
	return strings.TrimSpace(name)
}
