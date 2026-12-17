package main

import (
	"bytes"
	"image"
	"image/png"
	"maps"
)

// localStubs are the answers of a local run to the live hosts: the account
// calls of the frame, and the images of the landing page that the other
// sites serve.
func localStubs() map[string]stub {
	s := maps.Clone(accountStubs)
	s["https://decks."+liveDomain+"/random/decklist.webp"] = pngStub(1200, 860)

	for _, app := range []string{"chains", "bingo"} {
		s["https://"+app+"."+liveDomain+"/og/tile.webp"] = pngStub(600, 600)
		s["https://"+app+"."+liveDomain+"/og/mask.webp"] = pngStub(600, 600)
	}

	// The account page of a signed-in reader asks login and decks.
	s["https://login."+liveDomain+"/api/me"] = stub{
		status: 200, typ: "application/json",
		body: []byte(`{"user":{"name":"Test Reader","username":"tester"},` +
			`"identities":[{"id":"i1","provider":"google","label":"Google","email":"t@example.com"},` +
			`{"id":"i2","provider":"discord","label":"Discord"}],` +
			`"linkOptions":[{"id":"github","label":"GitHub","start":"https://login.` + liveDomain +
			`/start/github"}],"email":true,` +
			`"urls":{"linkEmail":"https://login.` + liveDomain + `/link/email"}}`),
	}
	s["https://decks."+liveDomain+"/api/account"] = stub{
		status: 200, typ: "application/json",
		body: []byte(`{"share":true,"decks":3,"tags":[{"name":"combo","decks":2}],` +
			`"fields":[{"name":"wins","label":"Wins","number":true,"decks":1}]}`),
	}
	s["https://decks."+liveDomain+"/api/sharing"] = stub{
		status: 200, typ: "application/json", body: []byte(`{"share":true}`),
	}

	return s
}

// pngStub is a gray image of a size. Chrome reads the image type from the
// bytes, so it also stands in for a JPEG or a WebP URL.
func pngStub(w, h int) stub {
	img := image.NewGray(image.Rect(0, 0, w, h))
	for i := range img.Pix {
		img.Pix[i] = 128
	}

	var b bytes.Buffer
	_ = png.Encode(&b, img)

	return stub{status: 200, typ: "image/png", body: b.Bytes()}
}
