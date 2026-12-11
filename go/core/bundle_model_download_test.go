package core

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestAModelFileIsKeptOnlyWhenItDownloadedRight(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		response.Write([]byte("model of " + request.URL.Path))
	}))
	defer server.Close()
	rightSum := sha256.Sum256([]byte("model of /onnx/model.onnx"))
	folder := t.TempDir()

	err := downloadModel(context.Background(), server.URL, []ModelFile{{Name: "onnx/model.onnx", SHA256: hex.EncodeToString(rightSum[:])}}, folder)
	expectEqual(t, err == nil, true)
	expectEqual(t, string(must[[]byte](t)(os.ReadFile(filepath.Join(folder, "onnx/model.onnx")))), "model of /onnx/model.onnx")

	err = downloadModel(context.Background(), server.URL, []ModelFile{{Name: "tokenizer.json", SHA256: "not its sum"}}, folder)
	expectEqual(t, err.Error(), "tokenizer.json didn't download right.")
	_, missing := os.Stat(filepath.Join(folder, "tokenizer.json.part"))
	expectEqual(t, os.IsNotExist(missing), true)
}
