package card

import (
	"bytes"
	"context"
	"encoding/base64"
	"html/template"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"io"
	"net/http"
	"regexp"
	"sync"
	"time"

	"github.com/OaHaij666/alonabot-plugin-group-activity/internal/rank"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

const (
	qqAvatarEndpoint = "https://q1.qlogo.cn/g"
	avatarBudget     = 2 * time.Second
	avatarMaxBytes   = 512 << 10
	avatarMaxSide    = 1024
	avatarSide       = 100
)

var (
	qqID      = regexp.MustCompile(`^[1-9][0-9]{4,11}$`)
	qqAvatars = avatarFetcher{
		endpoint: qqAvatarEndpoint,
		client: &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}},
		slots: make(chan struct{}, 12),
	}
)

// Avatars holds only images we've decoded and re-encoded, not remote URLs.
type Avatars map[string]template.URL

// LoadQQAvatars shares one short deadline across all members. Failed lookups
// leave that member's fallback intact without delaying Chromium or other rows.
func LoadQQAvatars(ctx context.Context, entries []rank.Entry) Avatars {
	ctx, cancel := context.WithTimeout(ctx, avatarBudget)
	defer cancel()
	return qqAvatars.load(ctx, entries)
}

type avatarFetcher struct {
	endpoint string
	client   *http.Client
	slots    chan struct{}
}

func (f avatarFetcher) load(ctx context.Context, entries []rank.Entry) Avatars {
	out := make(Avatars)
	seen := make(map[string]bool, len(entries))
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, e := range entries {
		if !qqID.MatchString(e.Member) || seen[e.Member] {
			continue
		}
		seen[e.Member] = true
		wg.Go(func() {
			if src := f.fetch(ctx, e.Member); src != "" {
				mu.Lock()
				out[e.Member] = src
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	return out
}

func (f avatarFetcher) fetch(ctx context.Context, id string) template.URL {
	select {
	case f.slots <- struct{}{}:
		defer func() { <-f.slots }()
	case <-ctx.Done():
		return ""
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, f.endpoint+"?b=qq&nk="+id+"&s=100", nil)
	if err != nil {
		return ""
	}
	resp, err := f.client.Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.ContentLength > avatarMaxBytes {
		return ""
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, avatarMaxBytes+1))
	if err != nil || len(data) > avatarMaxBytes || ctx.Err() != nil {
		return ""
	}
	return inlineAvatar(data)
}

func inlineAvatar(data []byte) template.URL {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width < 1 || cfg.Height < 1 || max(cfg.Width, cfg.Height) > avatarMaxSide {
		return ""
	}
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil || src.Bounds().Size() != image.Pt(cfg.Width, cfg.Height) {
		return ""
	}
	bounds := src.Bounds()
	side := min(bounds.Dx(), bounds.Dy())
	origin := bounds.Min.Add(image.Pt((bounds.Dx()-side)/2, (bounds.Dy()-side)/2))
	dim := min(avatarSide, side)
	thumb := image.NewNRGBA(image.Rect(0, 0, dim, dim))
	draw.ApproxBiLinear.Scale(thumb, thumb.Bounds(), src, image.Rectangle{Min: origin, Max: origin.Add(image.Pt(side, side))}, draw.Src, nil)
	// An entirely transparent response would still look like a missing avatar.
	for i := 3; i < len(thumb.Pix); i += 4 {
		if thumb.Pix[i] != 0 {
			var buf bytes.Buffer
			enc := png.Encoder{CompressionLevel: png.BestSpeed}
			if enc.Encode(&buf, thumb) == nil {
				return template.URL("data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes()))
			}
			break
		}
	}
	return ""
}
