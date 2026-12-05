package httpserver_test

import (
	"errors"
	"net/http"
	"testing"

	"github.com/minectl-fn/internal/httpserver"
)

func TestParsePort(t *testing.T) {
	t.Parallel()

	tests := []struct {
		value   string
		want    int
		wantErr bool
	}{
		{value: "", want: httpserver.DefaultPort, wantErr: false},
		{value: "8081", want: 8081, wantErr: false},
		{value: "65535", want: 65535, wantErr: false},
		{value: "0", want: 0, wantErr: true},
		{value: "65536", want: 0, wantErr: true},
		{value: "80\nfake log line", want: 0, wantErr: true},
	}

	for _, test := range tests {
		t.Run(test.value, func(t *testing.T) {
			t.Parallel()

			got, err := httpserver.ParsePort(test.value)
			if test.wantErr {
				if !errors.Is(err, httpserver.ErrInvalidPort) {
					t.Fatalf("ParsePort(%q) error = %v, want ErrInvalidPort", test.value, err)
				}

				return
			}

			if err != nil {
				t.Fatalf("ParsePort(%q) error = %v", test.value, err)
			}

			if got != test.want {
				t.Errorf("ParsePort(%q) = %d, want %d", test.value, got, test.want)
			}
		})
	}
}

func TestNewSetsTimeouts(t *testing.T) {
	t.Parallel()

	server := httpserver.New(8080, http.NotFoundHandler())

	if server.Addr != ":8080" {
		t.Errorf("Addr = %q, want :8080", server.Addr)
	}

	if server.ReadHeaderTimeout == 0 || server.ReadTimeout == 0 || server.WriteTimeout == 0 || server.IdleTimeout == 0 {
		t.Errorf("server has a zero timeout: %+v", server)
	}
}
