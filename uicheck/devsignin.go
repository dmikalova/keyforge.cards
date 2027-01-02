package main

import (
	"context"
	"net/http"
	"net/url"

	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/chromedp"
)

// devSignIn signs a test person in at /dev/sign-in of a local site. The
// handler answers only a loopback Host, and the page is at keyforge.cards, so
// the check asks localhost on the same port and gives the cookies to Chrome
// for the page's host.
func (c *checker) devSignIn(as string) bool {
	u, err := url.Parse(c.p.url)
	if err != nil {
		c.expect("dev sign-in URL", false, err)

		return false
	}

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet,
		"http://localhost:"+u.Port()+"/dev/sign-in?as="+url.QueryEscape(as), nil)
	if err != nil {
		c.expect("dev sign-in request", false, err)

		return false
	}

	hc := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}

	resp, err := hc.Do(req)
	if err != nil {
		c.expect("dev sign-in", false, err)

		return false
	}

	_ = resp.Body.Close()

	cookies := resp.Cookies()
	c.expect("the dev sign-in sets the session and the hint",
		resp.StatusCode == http.StatusSeeOther && len(cookies) == 2, resp.Status)

	for _, k := range cookies {
		err := chromedp.Run(c.ctx, network.SetCookie(k.Name, k.Value).
			WithDomain(u.Hostname()).WithPath("/").WithHTTPOnly(k.HttpOnly))
		if err != nil {
			c.expect("set the dev cookie "+k.Name, false, err)

			return false
		}
	}

	return len(cookies) == 2
}
