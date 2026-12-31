// Package services lists the AI services that an administrator can choose.
package services

import (
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"time"

	"github.com/d-rouge/labcontroller/internal/assistant"
	"github.com/d-rouge/labcontroller/internal/assistant/claude"
	"github.com/d-rouge/labcontroller/internal/assistant/openai"
)

const (
	callTimeout     = 90 * time.Second
	maxResponseSize = 4 << 20
)

// Service is an AI service. Its models change over time, so Models only suggests some, with the default first.
type Service struct {
	ID, Name string
	Models   []string

	address, path string
	model         *regexp.Regexp
	open          func(client *http.Client, address, key, model string) assistant.Provider
}

var all = []Service{
	{
		ID: "openai", Name: "OpenAI", Models: []string{"gpt-6.2-sol", "gpt-6.3-astra", "gpt-6.1-terra"},
		address: "https://api.openai.com", model: regexp.MustCompile(`^[a-z0-9][a-z0-9._:-]{0,99}$`),
		open: func(c *http.Client, address, key, model string) assistant.Provider {
			return openai.New(c, address, key, model)
		},
	},
	{
		ID: "anthropic", Name: "Anthropic", Models: []string{"claude-opus-5-6", "claude-sonnet-5-6"},
		address: "https://api.anthropic.com", model: regexp.MustCompile(`^claude-[a-z0-9.-]{1,60}$`),
		open: func(c *http.Client, address, key, model string) assistant.Provider {
			return claude.New(c, address, key, model)
		},
	},
	{
		ID: "deepseek", Name: "DeepSeek", Models: []string{"deepseek-v4-pro", "deepseek-flash"},
		address: "https://api.deepseek.com", path: "/anthropic", model: regexp.MustCompile(`^deepseek-[a-z0-9.-]{1,60}$`),
		open: func(c *http.Client, address, key, model string) assistant.Provider {
			return claude.NewDeepSeek(c, address, key, model)
		},
	},
}

// All returns the services in the order to show them.
func All() []Service { return slices.Clone(all) }

func Find(id string) (Service, bool) {
	i := slices.IndexFunc(all, func(s Service) bool { return s.ID == id })
	if i < 0 {
		return Service{}, false
	}
	return all[i], true
}

// Accepts tells whether the name can be a model of the service, not whether the model exists.
func (s Service) Accepts(model string) bool { return s.model.MatchString(model) }

var validKey = regexp.MustCompile(`^[!-~]{8,500}$`)

// ValidKey accepts any key that fits in a header.
func ValidKey(key string) bool { return validKey.MatchString(key) }

// Connector opens providers that share their connections.
type Connector struct {
	client  *http.Client
	standIn string
}

// NewConnector uses the real services. With a stand-in address, which is only for tests, it contacts nothing else.
func NewConnector(standIn string) *Connector {
	return &Connector{standIn: standIn, client: &http.Client{
		Timeout: callTimeout,
		Transport: limitedTransport{&http.Transport{
			Proxy: http.ProxyFromEnvironment, ForceAttemptHTTP2: true, TLSHandshakeTimeout: 10 * time.Second,
			MaxIdleConns: 4, IdleConnTimeout: 60 * time.Second,
		}},
		// A redirect could carry the key and the data elsewhere.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

// Open prepares a provider without contacting the service.
func (c *Connector) Open(id, key, model string) (assistant.Provider, error) {
	service, known := Find(id)
	if !known || !service.Accepts(model) || !ValidKey(key) {
		return nil, fmt.Errorf("unusable settings for the AI service %q", id)
	}
	address := service.address
	if c.standIn != "" {
		address = c.standIn
	}
	return service.open(c.client, address+service.path, key, model), nil
}

type limitedTransport struct{ next http.RoundTripper }

func (t limitedTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	response, err := t.next.RoundTrip(r)
	if err == nil {
		response.Body = http.MaxBytesReader(nil, response.Body, maxResponseSize)
	}
	return response, err
}
