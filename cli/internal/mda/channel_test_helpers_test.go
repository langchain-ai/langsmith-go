package mda

import (
	"sync"
	"testing"
)

// sequenceStub answers each request with the next of responses, then 500s.
func sequenceStub(t *testing.T, responses ...cannedResponse) *stubServer {
	t.Helper()
	var mu sync.Mutex
	next := 0
	return newStubServer(t, func(recordedRequest) (int, string) {
		mu.Lock()
		defer mu.Unlock()
		if next >= len(responses) {
			return 500, `{"detail":"unexpected request"}`
		}
		response := responses[next]
		next++
		return response.status, response.body
	})
}

// fileEnv is an Env that reads only the given env-file values, never the
// developer's shell.
func fileEnv(pairs ...string) Env {
	file := map[string]string{}
	for index := 0; index+1 < len(pairs); index += 2 {
		file[pairs[index]] = pairs[index+1]
	}
	return Env{File: file, Process: func(string) string { return "" }}
}

// stubClient is a client whose host backend and platform API are stub.
func stubClient(t *testing.T, stub *stubServer) *Client {
	t.Helper()
	return testClient(t, stub.URL, stub.URL, "")
}
