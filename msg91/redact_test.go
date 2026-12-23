package msg91

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/KARTIKrocks/gosms"
)

type failingTransport struct{ err error }

func (t failingTransport) RoundTrip(*http.Request) (*http.Response, error) { return nil, t.err }

// TestOTPErrorsDoNotLeakQuery checks that the phone number and code, which the
// MSG91 OTP API takes as query parameters, never reach an error message.
func TestOTPErrorsDoNotLeakQuery(t *testing.T) {
	const phone, code = "+919812345678", "482913"

	calls := map[string]func(context.Context, *Provider) error{
		"SendOTP": func(ctx context.Context, p *Provider) error {
			_, err := p.SendOTP(ctx, &gosms.OTPRequest{Phone: phone, OTP: code, TemplateID: "tpl"})
			return err
		},
		"VerifyOTP": func(ctx context.Context, p *Provider) error {
			_, err := p.VerifyOTP(ctx, phone, code)
			return err
		},
		"ResendOTP": func(ctx context.Context, p *Provider) error {
			return p.ResendOTP(ctx, phone, "text")
		},
	}

	// A valid base URL fails in the transport; an invalid one fails while the
	// request is being built. Both error paths carry the endpoint.
	baseURLs := map[string]string{
		"transport":     "https://msg91.invalid",
		"request build": "https://msg91.invalid/\x7f",
	}

	for name, call := range calls {
		for stage, baseURL := range baseURLs {
			t.Run(name+"/"+stage, func(t *testing.T) {
				p, err := NewProvider(Config{
					AuthKey:    "key",
					BaseURL:    baseURL,
					HTTPClient: &http.Client{Transport: failingTransport{context.DeadlineExceeded}},
				})
				if err != nil {
					t.Fatalf("NewProvider: %v", err)
				}

				err = call(t.Context(), p)
				if err == nil {
					t.Fatal("expected an error")
				}
				for _, secret := range []string{"919812345678", code} {
					if strings.Contains(err.Error(), secret) {
						t.Errorf("error leaks %q: %v", secret, err)
					}
				}

				urlErr, ok := errors.AsType[*url.Error](err)
				if !ok {
					t.Fatalf("errors.As(*url.Error) = false: %v", err)
				}
				if strings.Contains(urlErr.URL, "?") {
					t.Errorf("url.Error.URL keeps its query: %q", urlErr.URL)
				}
				if stage == "transport" && !errors.Is(err, context.DeadlineExceeded) {
					t.Errorf("errors.Is(DeadlineExceeded) = false: %v", err)
				}
			})
		}
	}
}
