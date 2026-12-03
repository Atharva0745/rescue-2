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
	if req.CostMillis != 20 || req.DeadlineMS != 10000 {
		t.Fatalf("defaults = cost %d deadline %d", req.CostMillis, req.DeadlineMS)
	}
}

func TestDecodeUsesFrozenMethodCostDefaults(t *testing.T) {
	tests := map[string]int{
		"check_info":      20,
		"report_location": 50,
		"request_rescue":  50,
		"update_request":  30,
	}
	for method, want := range tests {
		t.Run(method, func(t *testing.T) {
			r := httptest.NewRequest("POST", "/", strings.NewReader(`{"request_id":"abc","method":"`+method+`"}`))
			req, err := Decode(r, 4096)
			if err != nil {
				t.Fatal(err)
			}
			if req.CostMillis != want {
				t.Fatalf("default cost = %d, want %d", req.CostMillis, want)
			}
		})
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
