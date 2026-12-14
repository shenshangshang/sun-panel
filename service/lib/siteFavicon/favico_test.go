package siteFavicon

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
)

func TestDownloadImage(t *testing.T) {
	const limit = 8
	for _, tc := range []struct {
		name                 string
		headStatus, headSize int
		getStatus, getSize   int // -1 forces chunked transfer
		body, wantError      string
	}{
		{"fallback501", 501, 0, 200, 4, "icon", ""},
		{"fallback405", 405, 0, 200, 4, "icon", ""},
		{"normal", 200, 4, 200, 4, "icon", ""},
		{"headDenied", 403, 0, 0, 0, "", "403"},
		{"headTooLarge", 200, 9, 0, 0, "", "文件太大"},
		{"declaredTooLarge", 501, 0, 200, 9, "short", "文件太大"},
		{"headUnderstates", 200, 4, 200, 9, "123456789", "文件太大"},
		{"chunked", 501, 0, 200, -1, "icon", ""},
		{"chunkedTooLarge", 501, 0, 200, -1, "123456789", "文件太大"},
		{"normalChunkedTooLarge", 200, 4, 200, -1, "123456789", "文件太大"},
		{"exactLimit", 200, 8, 200, 8, "12345678", ""},
		{"chunkedExactLimit", 501, 0, 200, -1, "12345678", ""},
		{"getFailed", 501, 0, 503, 0, "", "503"},
		{"truncated", 501, 0, 200, 8, "short", "unexpected EOF"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var methods []string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				methods = append(methods, r.Method)
				if r.Method == http.MethodHead {
					w.Header().Set("Content-Length", strconv.Itoa(tc.headSize))
					w.WriteHeader(tc.headStatus)
					return
				}
				if tc.getStatus == 0 {
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				if tc.getSize >= 0 {
					w.Header().Set("Content-Length", strconv.Itoa(tc.getSize))
				}
				w.WriteHeader(tc.getStatus)
				if tc.getSize < 0 {
					w.(http.Flusher).Flush()
				}
				io.WriteString(w, tc.body)
			}))
			dir := t.TempDir()
			file, err := DownloadImage(srv.URL+"/favicon.ico", dir, limit)
			srv.Close()
			want := "HEAD"
			if tc.getStatus != 0 {
				want += ",GET"
			}
			if got := strings.Join(methods, ","); got != want {
				t.Errorf("methods = %s, want %s", got, want)
			}
			if tc.wantError != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantError) || file != nil {
					t.Errorf("got file=%v err=%v, want %q", file, err, tc.wantError)
				}
				if tc.name == "truncated" && !errors.Is(err, io.ErrUnexpectedEOF) {
					t.Errorf("expected unexpected EOF, got %v", err)
				}
				if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
					t.Errorf("expected empty directory, entries=%v err=%v", entries, err)
				}
				return
			}
			if err != nil || file == nil {
				t.Fatalf("download failed: %v", err)
			}
			data, err := os.ReadFile(file.Name())
			if err != nil || string(data) != tc.body {
				t.Errorf("download mismatch: size=%d err=%v", len(data), err)
			}
		})
	}
}
