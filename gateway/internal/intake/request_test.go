package intake

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDecodeDefaultsAndValidation(t *testing.T) {
	r := httptest.NewRequest("POST", "/", strings.NewReader(`{"request_id":"abc","method":"check_info"}`))
	req, err := Decode(r, 4096)
	if err != nil {
		t.Fatal(err)
	}
	if req.CostMillis != 1 || req.DeadlineMS != 10000 {
		t.Fatalf("defaults = cost %d deadline %d", req.CostMillis, req.DeadlineMS)
	}
}

func TestDecodeRejectsInvalidMethod(t *testing.T) {
	r := httptest.NewRequest("POST", "/", strings.NewReader(`{"request_id":"abc","method":"delete_all"}`))
	if _, err := Decode(r, 4096); err == nil {
		t.Fatal("invalid method accepted")
	}
}

func TestDecodeAcceptsTrailingWhitespace(t *testing.T) {
	r := httptest.NewRequest("POST", "/", strings.NewReader("{\"request_id\":\"abc\",\"method\":\"check_info\"}\r\n"))
	if _, err := Decode(r, 4096); err != nil {
		t.Fatal(err)
	}
}
