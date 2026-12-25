package service

import "net/http"

func testRequest(authorization string) *http.Request {
	request, _ := http.NewRequest(http.MethodPost, "http://127.0.0.1/mcp", nil)
	request.Header.Set("Authorization", authorization)
	return request
}
