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

// nestingTransport fails like a custom transport that makes its own request:
// its error carries the full URL a second time, inside the cause.
type nestingTransport struct{}

func (nestingTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	return nil, &url.Error{Op: "Post", URL: r.URL.String(), Err: context.DeadlineExceeded}
}

// TestOTPErrorsDoNotLeakThroughCause checks that a cause repeating the URL is
// not printed, while the caller can still inspect it.
func TestOTPErrorsDoNotLeakThroughCause(t *testing.T) {
	p, err := NewProvider(Config{AuthKey: "key", HTTPClient: &http.Client{Transport: nestingTransport{}}})
	if err != nil {
		t.Fatalf("NewProvider: %v", err)
	}

	_, err = p.VerifyOTP(t.Context(), "+919812345678", "482913")
	if err == nil {
		t.Fatal("expected an error")
	}
	for _, secret := range []string{"919812345678", "482913"} {
		if strings.Contains(err.Error(), secret) {
			t.Errorf("error leaks %q: %v", secret, err)
		}
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("errors.Is(DeadlineExceeded) = false: %v", err)
	}
	if urlErr, ok := errors.AsType[*url.Error](err); !ok || !urlErr.Timeout() {
		t.Errorf("Timeout() is lost: %v", err)
	}
}
