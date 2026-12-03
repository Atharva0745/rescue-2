package intake

import (
	"encoding/json"
	"fmt"
	"net/http"
)

type Request struct {
	RequestID  string `json:"request_id"`
	Method     string `json:"method"`
	CostMillis int    `json:"cost_ms"`
	DeadlineMS int64  `json:"deadline_ms"`
}

func Decode(r *http.Request, maxBodyBytes int64) (Request, error) {
	r.Body = http.MaxBytesReader(nil, r.Body, maxBodyBytes)
	decoder := json.NewDecoder(r.Body)
	var req Request
	if err := decoder.Decode(&req); err != nil {
		return req, fmt.Errorf("invalid JSON")
	}

	var extra any
	if err := decoder.Decode(&extra); err == nil {
		return req, fmt.Errorf("multiple JSON values are not allowed")
	}

	if len(req.RequestID) < 1 || len(req.RequestID) > 128 {
		return req, fmt.Errorf("request_id length must be 1-128")
	}
	allowed := map[string]bool{
		"check_info": true, "report_location": true,
		"request_rescue": true, "update_request": true,
	}
	if req.Method == "" {
		req.Method = "report_location"
	}
	if !allowed[req.Method] {
		return req, fmt.Errorf("unsupported method")
	}
	if req.CostMillis < 0 || req.CostMillis > 10000 {
		return req, fmt.Errorf("cost_ms must be 0-10000")
	}
	if req.CostMillis == 0 {
		req.CostMillis = defaultCostMillis(req.Method)
	}
	if req.DeadlineMS == 0 {
		req.DeadlineMS = 10000
	}
	if req.DeadlineMS < 1 || req.DeadlineMS > 60000 {
		return req, fmt.Errorf("deadline_ms must be 1-60000")
	}
	return req, nil
}

func defaultCostMillis(method string) int {
	switch method {
	case "check_info":
		return 20
	case "report_location", "request_rescue":
		return 50
	case "update_request":
		return 30
	default:
		return 1
	}
}
