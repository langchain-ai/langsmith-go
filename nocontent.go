package langsmith

import (
	"bufio"
	"io"
	"net/http"
	"strings"

	"github.com/langchain-ai/langsmith-go/internal/requestconfig"
)

// withNoContentAsEmptyJSON makes a 204 No Content, or a success with an empty
// body, read as an empty JSON object when the response is decoded into a typed
// destination. Methods generated for an endpoint that returns 200 with a body
// decode the response; without this, an endpoint that moves to 204 would make
// them fail on the empty body.
//
// Raw destinations ([]byte, string, *http.Response) get the response exactly as
// sent. The destination is read when the request runs, since a caller's
// option.WithResponseBodyInto is applied after the client defaults.
func withNoContentAsEmptyJSON() requestconfig.RequestOption {
	return requestconfig.RequestOptionFunc(func(cfg *requestconfig.RequestConfig) error {
		cfg.Middlewares = append(cfg.Middlewares, func(req *http.Request, next func(*http.Request) (*http.Response, error)) (*http.Response, error) {
			res, err := next(req)
			if err != nil || res == nil || !decodesJSON(cfg.ResponseBodyInto) || !hasNoBody(res) {
				return res, err
			}
			_ = res.Body.Close()
			res.Body = io.NopCloser(strings.NewReader("{}"))
			res.ContentLength = 2
			res.Header = res.Header.Clone()
			if res.Header == nil {
				res.Header = http.Header{}
			}
			res.Header.Set("Content-Type", "application/json")
			return res, nil
		})
		return nil
	})
}

// decodesJSON reports whether the request config decodes the response body as
// JSON into dst, rather than handing it over raw or not reading it.
func decodesJSON(dst any) bool {
	switch dst.(type) {
	case nil, *[]byte, *string, **string, **http.Response:
		return false
	}
	return true
}

// hasNoBody reports whether res is a success that carries no body: a 204, or
// a 2xx whose body is empty. A zero ContentLength isn't trusted, since
// responses built by custom transports leave it unset while carrying a body,
// so it peeks at the body and leaves any bytes it read in place.
func hasNoBody(res *http.Response) bool {
	if res.StatusCode == http.StatusNoContent {
		return true
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 || res.ContentLength > 0 {
		return false
	}
	if res.Body == nil || res.Body == http.NoBody {
		return true
	}
	body := bufio.NewReader(res.Body)
	if _, err := body.Peek(1); err == io.EOF {
		return true
	}
	res.Body = struct {
		io.Reader
		io.Closer
	}{body, res.Body}
	return false
}
