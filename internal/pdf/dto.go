package pdf

import (
	"errors"
	"net/url"
	"regexp"
)

type Webhook struct {
	URL           string         `json:"url"`
	CustomPayload map[string]any `json:"customPayload,omitempty"`
}

type Margin struct {
	Top    *Length `json:"top,omitempty"`
	Bottom *Length `json:"bottom,omitempty"`
	Left   *Length `json:"left,omitempty"`
	Right  *Length `json:"right,omitempty"`
}

// Options mirrors Puppeteer's PDFOptions.
type Options struct {
	Format              string  `json:"format,omitempty"`
	Width               *Length `json:"width,omitempty"`
	Height              *Length `json:"height,omitempty"`
	Landscape           bool    `json:"landscape,omitempty"`
	PrintBackground     bool    `json:"printBackground,omitempty"`
	Scale               float64 `json:"scale,omitempty"`
	PageRanges          string  `json:"pageRanges,omitempty"`
	Margin              *Margin `json:"margin,omitempty"`
	DisplayHeaderFooter bool    `json:"displayHeaderFooter,omitempty"`
	HeaderTemplate      string  `json:"headerTemplate,omitempty"`
	FooterTemplate      string  `json:"footerTemplate,omitempty"`
	PreferCSSPageSize   bool    `json:"preferCSSPageSize,omitempty"`
}

type Request struct {
	URL            string   `json:"url"`
	Webhook        *Webhook `json:"webhook,omitempty"`
	ContainerClass string   `json:"containerClass,omitempty"`
	Options        *Options `json:"options,omitempty"`
}

var classRe = regexp.MustCompile(`^[A-Za-z_-][A-Za-z0-9_-]*$`)

func (r Request) Validate() error {
	if !isHTTPURL(r.URL) {
		return errors.New("url must be a valid http(s) URL")
	}
	if r.Webhook != nil && !isHTTPURL(r.Webhook.URL) {
		return errors.New("webhook.url must be a valid http(s) URL")
	}
	if r.ContainerClass != "" && !classRe.MatchString(r.ContainerClass) {
		return errors.New("containerClass must be a valid CSS class name")
	}
	return nil
}

func isHTTPURL(s string) bool {
	u, err := url.Parse(s)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}
