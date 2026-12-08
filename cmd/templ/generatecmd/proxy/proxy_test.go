package proxy

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/andybalholm/brotli"
	"github.com/google/go-cmp/cmp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/net/html"
)

func TestRoundTripper(t *testing.T) {
	tests := []struct {
		name         string
		headers      map[string]string
		expectedSkip string
	}{
		{
			name:         "htmx requests skip modification",
			headers:      map[string]string{"HX-Request": "true"},
			expectedSkip: "true",
		},
		{
			name:         "Datastar requests skip modification",
			headers:      map[string]string{"Datastar-Request": "true"},
			expectedSkip: "true",
		},
		{
			name:         "Non-htmx and Datastar requests do not skip modification",
			headers:      map[string]string{},
			expectedSkip: "",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			rt := &roundTripper{}
			req := httptest.NewRequest("GET", "http://example.com", nil)
			for k, v := range tc.headers {
				req.Header.Set(k, v)
			}
			resp := &http.Response{Header: make(http.Header)}
			rt.setShouldSkipResponseModificationHeader(req, resp)
			assert.Equal(t, tc.expectedSkip, resp.Header.Get("templ-skip-modify"))
		})
	}
}

func getScriptTag(t *testing.T, nonce string) string {
	script := reloadScript(nonce)
	var buf bytes.Buffer
	err := html.Render(&buf, script)
	require.NoError(t, err, "rendering script tag")
	return buf.String()
}

func TestProxy(t *testing.T) {
	t.Run("plain: non-html content is not modified", func(t *testing.T) {
		// Arrange
		r := &http.Response{
			Body:   io.NopCloser(strings.NewReader(`{"key": "value"}`)),
			Header: make(http.Header),
			Request: &http.Request{
				URL: &url.URL{
					Scheme: "http",
					Host:   "example.com",
				},
			},
		}
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Content-Length", "16")

		// Act
		log := slog.New(slog.NewJSONHandler(io.Discard, nil))
		h := New(log, "http", "127.0.0.1", 7474, &url.URL{Scheme: "http", Host: "example.com"})
		err := h.modifyResponse(r)
		require.NoError(t, err)

		// Assert
		assert.Equal(t, "16", r.Header.Get("Content-Length"))
		actualBody, err := io.ReadAll(r.Body)
		require.NoError(t, err, "reading response")
		if diff := cmp.Diff(`{"key": "value"}`, string(actualBody)); diff != "" {
			t.Errorf("unexpected response body (-got +want):\n%s", diff)
		}
	})
	t.Run("plain: if the response contains templ-skip-modify header, it is not modified", func(t *testing.T) {
		// Arrange
		r := &http.Response{
			Body:   io.NopCloser(strings.NewReader(`Hello`)),
			Header: make(http.Header),
			Request: &http.Request{
				URL: &url.URL{
					Scheme: "http",
					Host:   "example.com",
				},
			},
		}
		r.Header.Set("Content-Type", "text/html")
		r.Header.Set("Content-Length", "5")
		r.Header.Set("templ-skip-modify", "true")

		// Act
		log := slog.New(slog.NewJSONHandler(io.Discard, nil))
		h := New(log, "http", "127.0.0.1", 7474, &url.URL{Scheme: "http", Host: "example.com"})
		err := h.modifyResponse(r)
		require.NoError(t, err)

		// Assert
		assert.Equal(t, "5", r.Header.Get("Content-Length"))
		actualBody, err := io.ReadAll(r.Body)
		require.NoError(t, err, "reading response")
		if diff := cmp.Diff(`Hello`, string(actualBody)); diff != "" {
			t.Errorf("unexpected response body (-got +want):\n%s", diff)
		}
	})
	t.Run("plain: body tags get the script inserted", func(t *testing.T) {
		// Arrange
		r := &http.Response{
			Body:   io.NopCloser(strings.NewReader(`<html><body></body></html>`)),
			Header: make(http.Header),
			Request: &http.Request{
				URL: &url.URL{
					Scheme: "http",
					Host:   "example.com",
				},
			},
		}
		r.Header.Set("Content-Type", "text/html, charset=utf-8")
		r.Header.Set("Content-Length", "26")

		expectedString, err := insertScriptTagIntoBody("", `<html><body></body></html>`)
		require.NoError(t, err, "inserting script")
		require.Contains(t, expectedString, getScriptTag(t, ""))

		// Act
		log := slog.New(slog.NewJSONHandler(io.Discard, nil))
		h := New(log, "http", "127.0.0.1", 7474, &url.URL{Scheme: "http", Host: "example.com"})
		require.NoError(t, h.modifyResponse(r))

		// Assert
		assert.Equal(t, strconv.Itoa(len(expectedString)), r.Header.Get("Content-Length"))
		actualBody, err := io.ReadAll(r.Body)
		require.NoError(t, err, "reading response")
		if diff := cmp.Diff(expectedString, string(actualBody)); diff != "" {
			t.Errorf("unexpected response body (-got +want):\n%s", diff)
		}
	})
	t.Run("plain: body tags get the script inserted with nonce", func(t *testing.T) {
		// Arrange
		r := &http.Response{
			Body:   io.NopCloser(strings.NewReader(`<html><body></body></html>`)),
			Header: make(http.Header),
			Request: &http.Request{
				URL: &url.URL{
					Scheme: "http",
					Host:   "example.com",
				},
			},
		}
		r.Header.Set("Content-Type", "text/html, charset=utf-8")
		r.Header.Set("Content-Length", "26")
		const nonce = "this-is-the-nonce"
		r.Header.Set("Content-Security-Policy", fmt.Sprintf("script-src 'nonce-%s'", nonce))

		expectedString, err := insertScriptTagIntoBody(nonce, `<html><body></body></html>`)
		require.NoError(t, err, "inserting script")
		require.Contains(t, expectedString, getScriptTag(t, nonce))

		// Act
		log := slog.New(slog.NewJSONHandler(io.Discard, nil))
		h := New(log, "http", "127.0.0.1", 7474, &url.URL{Scheme: "http", Host: "example.com"})
		require.NoError(t, h.modifyResponse(r))

		// Assert
		assert.Equal(t, strconv.Itoa(len(expectedString)), r.Header.Get("Content-Length"))
		actualBody, err := io.ReadAll(r.Body)
		require.NoError(t, err, "reading response")
		if diff := cmp.Diff(expectedString, string(actualBody)); diff != "" {
			t.Errorf("unexpected response body (-got +want):\n%s", diff)
		}
	})
	t.Run("plain: body tags get the script inserted ignoring js with body tags", func(t *testing.T) {
		// Arrange
		r := &http.Response{
			Body:   io.NopCloser(strings.NewReader(`<html><body><script>console.log("<body></body>")</script></body></html>`)),
			Header: make(http.Header),
			Request: &http.Request{
				URL: &url.URL{
					Scheme: "http",
					Host:   "example.com",
				},
			},
		}
		r.Header.Set("Content-Type", "text/html, charset=utf-8")
		r.Header.Set("Content-Length", "26")

		expectedString, err := insertScriptTagIntoBody("", `<html><body><script>console.log("<body></body>")</script></body></html>`)
		require.NoError(t, err, "inserting script")
		require.Contains(t, expectedString, getScriptTag(t, ""))
		require.Contains(t, expectedString, `console.log("<body></body>")`)

		// Act
		log := slog.New(slog.NewJSONHandler(io.Discard, nil))
		h := New(log, "http", "127.0.0.1", 7474, &url.URL{Scheme: "http", Host: "example.com"})
		require.NoError(t, h.modifyResponse(r))

		// Assert
		assert.Equal(t, strconv.Itoa(len(expectedString)), r.Header.Get("Content-Length"))
		actualBody, err := io.ReadAll(r.Body)
		require.NoError(t, err, "reading response")
		if diff := cmp.Diff(expectedString, string(actualBody)); diff != "" {
			t.Errorf("unexpected response body (-got +want):\n%s", diff)
		}
	})
	t.Run("gzip: non-html content is not modified", func(t *testing.T) {
		// Arrange
		r := &http.Response{
			Body:   io.NopCloser(strings.NewReader(`{"key": "value"}`)),
			Header: make(http.Header),
			Request: &http.Request{
				URL: &url.URL{
					Scheme: "http",
					Host:   "example.com",
				},
			},
		}
		r.Header.Set("Content-Type", "application/json")
		// It's not actually gzipped here, but it doesn't matter, it shouldn't get that far.
		r.Header.Set("Content-Encoding", "gzip")
		// Similarly, this is not the actual length of the gzipped content.
		r.Header.Set("Content-Length", "16")

		// Act
		log := slog.New(slog.NewJSONHandler(io.Discard, nil))
		h := New(log, "http", "127.0.0.1", 7474, &url.URL{Scheme: "http", Host: "example.com"})
		err := h.modifyResponse(r)
		require.NoError(t, err)

		// Assert
		assert.Equal(t, "16", r.Header.Get("Content-Length"))
		actualBody, err := io.ReadAll(r.Body)
		require.NoError(t, err, "reading response")
		if diff := cmp.Diff(`{"key": "value"}`, string(actualBody)); diff != "" {
			t.Errorf("unexpected response body (-got +want):\n%s", diff)
		}
	})
	t.Run("gzip: body tags get the script inserted", func(t *testing.T) {
		// Arrange
		body := `<html><body></body></html>`
		var buf bytes.Buffer
		gzw := gzip.NewWriter(&buf)
		_, err := gzw.Write([]byte(body))
		require.NoError(t, err, "writing gzip")
		require.NoError(t, gzw.Close())

		expectedString, err := insertScriptTagIntoBody("", body)
		require.NoError(t, err, "inserting script")

		var expectedBytes bytes.Buffer
		gzw = gzip.NewWriter(&expectedBytes)
		_, err = gzw.Write([]byte(expectedString))
		require.NoError(t, err, "writing gzip")
		require.NoError(t, gzw.Close())
		expectedLength := len(expectedBytes.Bytes())

		r := &http.Response{
			Body:   io.NopCloser(&buf),
			Header: make(http.Header),
			Request: &http.Request{
				URL: &url.URL{
					Scheme: "http",
					Host:   "example.com",
				},
			},
		}
		r.Header.Set("Content-Type", "text/html, charset=utf-8")
		r.Header.Set("Content-Encoding", "gzip")
		r.Header.Set("Content-Length", fmt.Sprintf("%d", expectedLength))

		// Act
		log := slog.New(slog.NewJSONHandler(io.Discard, nil))
		h := New(log, "http", "127.0.0.1", 7474, &url.URL{Scheme: "http", Host: "example.com"})
		err = h.modifyResponse(r)
		require.NoError(t, err)

		// Assert
		assert.Equal(t, strconv.Itoa(expectedLength), r.Header.Get("Content-Length"))

		gr, err := gzip.NewReader(r.Body)
		require.NoError(t, err, "reading response")
		actualBody, err := io.ReadAll(gr)
		require.NoError(t, err, "reading response")
		if diff := cmp.Diff(expectedString, string(actualBody)); diff != "" {
			t.Errorf("unexpected response body (-got +want):\n%s", diff)
		}
	})
	t.Run("brotli: body tags get the script inserted", func(t *testing.T) {
		// Arrange
		body := `<html><body></body></html>`
		var buf bytes.Buffer
		brw := brotli.NewWriter(&buf)
		_, err := brw.Write([]byte(body))
		require.NoError(t, err, "writing brotli")
		require.NoError(t, brw.Close())

		expectedString, err := insertScriptTagIntoBody("", body)
		require.NoError(t, err, "inserting script")

		var expectedBytes bytes.Buffer
		brw = brotli.NewWriter(&expectedBytes)
		_, err = brw.Write([]byte(expectedString))
		require.NoError(t, err, "writing brotli")
		require.NoError(t, brw.Close())
		expectedLength := len(expectedBytes.Bytes())

		r := &http.Response{
			Body:   io.NopCloser(&buf),
			Header: make(http.Header),
			Request: &http.Request{
				URL: &url.URL{
					Scheme: "http",
					Host:   "example.com",
				},
			},
		}
		r.Header.Set("Content-Type", "text/html, charset=utf-8")
		r.Header.Set("Content-Encoding", "br")
		r.Header.Set("Content-Length", fmt.Sprintf("%d", expectedLength))

		// Act
		log := slog.New(slog.NewJSONHandler(io.Discard, nil))
		h := New(log, "http", "127.0.0.1", 7474, &url.URL{Scheme: "http", Host: "example.com"})
		err = h.modifyResponse(r)
		require.NoError(t, err)

		// Assert
		assert.Equal(t, strconv.Itoa(expectedLength), r.Header.Get("Content-Length"))

		actualBody, err := io.ReadAll(brotli.NewReader(r.Body))
		require.NoError(t, err, "reading response")
		if diff := cmp.Diff(expectedString, string(actualBody)); diff != "" {
			t.Errorf("unexpected response body (-got +want):\n%s", diff)
		}
	})
	t.Run("stream: body tags get the script inserted", func(t *testing.T) {
		// Arrange
		reqReader, reqWriter := io.Pipe()
		r := &http.Response{
			Body:   reqReader,
			Header: make(http.Header),
			Request: &http.Request{
				URL: &url.URL{
					Scheme: "http",
					Host:   "example.com",
				},
			},
		}
		r.Header.Set("Content-Type", "text/html; charset=utf-8")
		r.Header.Set("Transfer-Encoding", "chunked")

		expectedString, err := insertScriptTagIntoBody("", `<html><head></head><body></body></html>`)
		require.NoError(t, err, "inserting script")
		require.Contains(t, expectedString, getScriptTag(t, ""))

		// Act
		log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
		h := New(log, "http", "127.0.0.1", 7474, &url.URL{Scheme: "http", Host: "example.com"})
		require.NoError(t, h.modifyResponse(r))

		streamingGap := 100 * time.Millisecond
		var writerErr1, writerErr2, reqWriterErr error
		go func() {
			_, writerErr1 = io.WriteString(reqWriter, `<html><head></head><body>`)
			time.Sleep(streamingGap) // simulate streaming
			_, writerErr2 = io.WriteString(reqWriter, `</body></html>`)
			reqWriterErr = reqWriter.Close()
		}()

		// Assert
		assert.Empty(t, r.Header.Get("Content-Length"))

		// Read the response body as it comes in, and look for at least one gap between tokens.
		// The measured gap is shorter than streamingGap, because the writer starts sleeping while
		// the reader is still tokenizing the first chunk, so the threshold allows for that.
		minGap := streamingGap / 2
		lastTime := time.Now()
		largestGap := time.Duration(0)
		sBB := &strings.Builder{}
		z := html.NewTokenizer(r.Body)
	tokenLoop:
		for {
			tt := z.Next()
			if since := time.Since(lastTime); since > largestGap {
				largestGap = since
			}
			lastTime = time.Now()

			switch tt {
			case html.ErrorToken:
				if z.Err() == io.EOF {
					break tokenLoop
				}
				t.Error("unexpected error token:", z.Err())
			default:
				_, err := sBB.Write([]byte(z.Token().String()))
				assert.NoError(t, err, "writing token")
			}
		}
		if diff := cmp.Diff(expectedString, sBB.String()); diff != "" {
			t.Errorf("unexpected response body (-got +want):\n%s", diff)
		}
		assert.GreaterOrEqual(t, largestGap, minGap)

		assert.NoError(t, writerErr1, "writing part 1 of response")
		assert.NoError(t, writerErr2, "writing part 2 of response")
		assert.NoError(t, reqWriterErr, "closing request writer")
	})
	t.Run("stream gzip: chunked gzip response has the script inserted", func(t *testing.T) {
		// Arrange: simulate a backend that sends a chunked, gzip-compressed HTML response.
		reqReader, reqWriter := io.Pipe()
		r := &http.Response{
			Body:          reqReader,
			Header:        make(http.Header),
			ContentLength: -1,
			Request: &http.Request{
				URL: &url.URL{
					Scheme: "http",
					Host:   "example.com",
				},
			},
		}
		r.Header.Set("Content-Type", "text/html; charset=utf-8")
		r.Header.Set("Content-Encoding", "gzip")
		r.Header.Set("Transfer-Encoding", "chunked")

		body := `<html><head></head><body></body></html>`
		expectedString, err := insertScriptTagIntoBody("", body)
		require.NoError(t, err, "inserting script")
		require.Contains(t, expectedString, getScriptTag(t, ""))

		// Act
		log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
		h := New(log, "http", "127.0.0.1", 7474, &url.URL{Scheme: "http", Host: "example.com"})
		require.NoError(t, h.modifyResponse(r))

		// Write gzip-compressed HTML to the pipe in chunks to simulate a streaming backend.
		var writerErr error
		go func() {
			gzw := gzip.NewWriter(reqWriter)
			if _, err := io.WriteString(gzw, body); err != nil {
				writerErr = err
			}
			if err := gzw.Close(); err != nil {
				writerErr = err
			}
			if err := reqWriter.Close(); err != nil {
				writerErr = err
			}
		}()

		// Assert: read the modified response and decompress it.
		gr, err := gzip.NewReader(r.Body)
		require.NoError(t, err, "creating gzip reader")
		actualBody, err := io.ReadAll(gr)
		require.NoError(t, err, "reading response")
		if diff := cmp.Diff(expectedString, string(actualBody)); diff != "" {
			t.Errorf("unexpected response body (-got +want):\n%s", diff)
		}
		assert.NoError(t, writerErr, "writing gzip to pipe")
	})
	t.Run("notify-proxy: sending POST request to /_templ/reload/events should receive reload sse event", func(t *testing.T) {
		// Arrange 1: create a test proxy server.
		dummyHandler := func(w http.ResponseWriter, r *http.Request) {}
		dummyServer := httptest.NewServer(http.HandlerFunc(dummyHandler))
		defer dummyServer.Close()

		u, err := url.Parse(dummyServer.URL)
		require.NoError(t, err, "parsing backend URL")
		log := slog.New(slog.NewJSONHandler(io.Discard, nil))
		handler := New(log, "http", "0.0.0.0", 0, u)
		proxyServer := httptest.NewServer(handler)
		defer proxyServer.Close()

		u2, err := url.Parse(proxyServer.URL)
		require.NoError(t, err, "parsing proxy URL")
		port, err := strconv.Atoi(u2.Port())
		require.NoError(t, err, "parsing proxy port")

		// Arrange 2: start a goroutine to listen for sse events.
		ctx := context.Background()
		ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()

		errChan := make(chan error)
		sseRespCh := make(chan string)
		sseListening := make(chan bool) // Coordination channel that ensures the SSE listener is started before notifying the proxy.
		go func() {
			req, err := http.NewRequestWithContext(ctx, "GET", fmt.Sprintf("%s/_templ/reload/events", proxyServer.URL), nil)
			if err != nil {
				errChan <- err
				return
			}
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				errChan <- err
				return
			}
			defer func() {
				_ = resp.Body.Close()
			}()

			sseListening <- true
			lines := []string{}
			scanner := bufio.NewScanner(resp.Body)
			for scanner.Scan() {
				lines = append(lines, scanner.Text())
				if scanner.Text() == "data: reload" {
					sseRespCh <- strings.Join(lines, "\n")
					return
				}
			}
			err = scanner.Err()
			if err != nil {
				errChan <- err
				return
			}
		}()

		// Act: notify the proxy.
		select { // Either SSE is listening or an error occurred.
		case <-sseListening:
			err = NotifyProxy(u2.Hostname(), port)
			require.NoError(t, err, "notifying proxy")
		case err := <-errChan:
			if err == nil {
				t.Fatalf("unexpected sse response: %v", err)
			}
		}

		// Assert.
		select { // Either SSE has a expected response or an error or timeout occurred.
		case resp := <-sseRespCh:
			assert.Contains(t, resp, "event: message\ndata: reload")
		case err := <-errChan:
			if err == nil {
				t.Fatalf("unexpected sse response: %v", err)
			}
		case <-ctx.Done():
			t.Fatalf("timeout waiting for sse response")
		}
	})
	t.Run("unsupported encodings result in a warning", func(t *testing.T) {
		// Arrange
		r := &http.Response{
			Body:   io.NopCloser(bytes.NewReader([]byte("<p>Data</p>"))),
			Header: make(http.Header),
			Request: &http.Request{
				URL: &url.URL{
					Scheme: "http",
					Host:   "example.com",
				},
			},
		}
		r.Header.Set("Content-Type", "text/html, charset=utf-8")
		r.Header.Set("Content-Encoding", "weird-encoding")

		// Act
		lh := newTestLogHandler(slog.LevelInfo)
		log := slog.New(lh)
		h := New(log, "http", "127.0.0.1", 7474, &url.URL{Scheme: "http", Host: "example.com"})
		err := h.modifyResponse(r)
		require.NoError(t, err)

		// Assert
		if len(lh.records) != 1 {
			var sb strings.Builder
			for _, record := range lh.records {
				sb.WriteString(record.Message)
				sb.WriteString("\n")
			}
			t.Fatalf("expected 1 log entry, but got %d: \n%s", len(lh.records), sb.String())
		}
		record := lh.records[0]
		assert.Equal(t, unsupportedContentEncoding, record.Message)
		assert.Equal(t, slog.LevelWarn, record.Level)
	})
}

func newTestLogHandler(level slog.Level) *testLogHandler {
	return &testLogHandler{
		m:       new(sync.Mutex),
		records: nil,
		level:   level,
	}
}

type testLogHandler struct {
	m       *sync.Mutex
	records []slog.Record
	level   slog.Level
}

func (h *testLogHandler) Enabled(ctx context.Context, l slog.Level) bool {
	return l >= h.level
}

func (h *testLogHandler) Handle(ctx context.Context, r slog.Record) error {
	h.m.Lock()
	defer h.m.Unlock()
	if r.Level < h.level {
		return nil
	}
	h.records = append(h.records, r)
	return nil
}

func (h *testLogHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return h
}

func (h *testLogHandler) WithGroup(name string) slog.Handler {
	return h
}

func TestParseNonce(t *testing.T) {
	for _, tc := range []struct {
		name     string
		csp      string
		expected string
	}{
		{
			name:     "empty csp",
			csp:      "",
			expected: "",
		},
		{
			name:     "simple csp",
			csp:      "script-src 'nonce-oLhVst3hTAcxI734qtB0J9Qc7W4qy09C'",
			expected: "oLhVst3hTAcxI734qtB0J9Qc7W4qy09C",
		},
		{
			name:     "simple csp without single quote",
			csp:      "script-src nonce-oLhVst3hTAcxI734qtB0J9Qc7W4qy09C",
			expected: "oLhVst3hTAcxI734qtB0J9Qc7W4qy09C",
		},
		{
			name:     "complete csp",
			csp:      "default-src 'self'; frame-ancestors 'self'; form-action 'self'; script-src 'strict-dynamic' 'nonce-4VOtk0Uo1l7pwtC';",
			expected: "4VOtk0Uo1l7pwtC",
		},
		{
			name:     "mdn example 1",
			csp:      "default-src 'self'",
			expected: "",
		},
		{
			name:     "mdn example 2",
			csp:      "default-src 'self' *.trusted.com",
			expected: "",
		},
		{
			name:     "mdn example 3",
			csp:      "default-src 'self'; img-src *; media-src media1.com media2.com; script-src userscripts.example.com",
			expected: "",
		},
		{
			name:     "mdn example 3 multiple sources",
			csp:      "default-src 'self'; img-src *; media-src media1.com media2.com; script-src userscripts.example.com foo.com 'strict-dynamic' 'nonce-4VOtk0Uo1l7pwtC'",
			expected: "4VOtk0Uo1l7pwtC",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			nonce := parseNonce(tc.csp)
			assert.Equal(t, tc.expected, nonce)
		})
	}
}

func TestStreamInsertAfterBodyOpen(t *testing.T) {
	t.Run("script tags with special characters are not escaped", func(t *testing.T) {
		input := `<html>
<head><title>Test</title></head>
<body>
<script>
var x = localStorage.getItem('test');
var y = true && false;
</script>
</body>
</html>`

		var output bytes.Buffer
		err := streamInsertAfterBodyOpen("", strings.NewReader(input), &output)
		require.NoError(t, err)

		result := output.String()

		assert.Contains(t, result, "localStorage.getItem('test')")
		assert.NotContains(t, result, "&#39;")
		assert.Contains(t, result, "true && false")
		assert.NotContains(t, result, "&amp;&amp;")
	})

	t.Run("large HTML with script tags maintains character integrity", func(t *testing.T) {
		var inputBuilder strings.Builder
		inputBuilder.WriteString(`<html>
<head><title>Test</title></head>
<body>
<script>
var x = localStorage.getItem('test');
var y = true && false;
alert("test");
</script>`)
		for i := range 50 {
			fmt.Fprintf(&inputBuilder, "<div>%d padding</div>\n", i)
		}
		inputBuilder.WriteString("</body></html>")
		input := inputBuilder.String()

		var output bytes.Buffer
		err := streamInsertAfterBodyOpen("", strings.NewReader(input), &output)
		require.NoError(t, err)

		result := output.String()

		assert.Contains(t, result, "localStorage.getItem('test')")
		assert.NotContains(t, result, "&#39;")
		assert.Contains(t, result, "true && false")
		assert.NotContains(t, result, "&amp;&amp;")
		assert.Contains(t, result, `alert("test")`)
	})

	t.Run("script with nonce attribute is inserted correctly", func(t *testing.T) {
		input := `<html><body><p>Content</p></body></html>`
		nonce := "test-nonce-123"

		var output bytes.Buffer
		err := streamInsertAfterBodyOpen(nonce, strings.NewReader(input), &output)
		require.NoError(t, err)

		result := output.String()

		assert.Contains(t, result, `nonce="`+nonce+`"`)
		assert.Contains(t, result, `src="/_templ/reload/script.js"`)
	})
}
