package llm

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func reply(content string) string {
	raw, _ := json.Marshal(map[string]any{
		"choices": []map[string]any{{"message": map[string]string{"content": content}}},
		"usage":   map[string]any{"prompt_tokens": 2500, "completion_tokens": 80},
	})
	return string(raw)
}

const allPass = `{"name":{"verdict":"pass","note":""},"description":{"verdict":"pass","note":""},"images":{"verdict":"pass","note":""},"severe":false}`

func TestModerate(t *testing.T) {
	var bodies []string
	var handler func(w http.ResponseWriter, call int)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		bodies = append(bodies, string(body))
		handler(w, len(bodies))
	}))
	defer server.Close()
	client := NewStylist("test-key")
	client.url = server.URL
	input := ModerationInput{Model: "qwen/x", SystemPrompt: "p", Question: "{}", Image: []byte{1}, Columns: 3, Rows: 2, ImageCount: 5}

	handler = func(w http.ResponseWriter, _ int) { w.Write([]byte(reply(allPass))) }
	verdict, attempt, _, err := client.Moderate(context.Background(), input)
	if err != nil || attempt.Usage.PromptTokens != 2500 {
		t.Fatalf("%v %+v", err, attempt)
	}
	if approved, notes := Decide(verdict); !approved || len(notes) != 0 {
		t.Fatalf("phải duyệt: %v", notes)
	}
	for _, want := range []string{`"reasoning_effort":"none"`, `"json_schema"`, "data:image/jpeg;base64,", "5 ảnh"} {
		if !strings.Contains(bodies[0], want) {
			t.Errorf("yêu cầu thiếu %s", want)
		}
	}

	// Model không nhận khuôn JSON thì thử lại bằng JSON thường
	bodies = nil
	handler = func(w http.ResponseWriter, call int) {
		if call == 1 {
			w.WriteHeader(400)
			w.Write([]byte(`{"error":{"message":"response_format json_schema is not supported"}}`))
			return
		}
		w.Write([]byte(reply(allPass)))
	}
	if _, _, _, err := client.Moderate(context.Background(), input); err != nil || len(bodies) != 2 || !strings.Contains(bodies[1], "json_object") {
		t.Fatalf("thử lại sai: %v %d", err, len(bodies))
	}

	bodies = nil
	handler = func(w http.ResponseWriter, _ int) { w.Header().Set("retry-after", "7"); w.WriteHeader(429) }
	if _, attempt, retry, err := client.Moderate(context.Background(), input); err == nil || retry != 7*time.Second || attempt.Outcome != OutcomeRateLimit {
		t.Fatalf("429 sai: %v %v %s", err, retry, attempt.Outcome)
	}

	// Đứt kết nối thì thử lại một lần
	bodies = nil
	handler = func(w http.ResponseWriter, call int) {
		if call == 1 {
			connection, _, err := w.(http.Hijacker).Hijack()
			if err == nil {
				connection.Close()
			}
			return
		}
		w.Write([]byte(reply(allPass)))
	}
	if _, _, _, err := client.Moderate(context.Background(), input); err != nil || len(bodies) != 2 {
		t.Fatalf("phải thử lại khi đứt kết nối: %v %d", err, len(bodies))
	}

	// Thiếu tiêu chí hoặc giá trị lạ không bao giờ được coi là đạt
	for _, bad := range []string{`{}`, `{"name":{"verdict":"ok","note":""}}`, `không phải json`} {
		handler = func(w http.ResponseWriter, _ int) { w.Write([]byte(reply(bad))) }
		if _, attempt, _, err := client.Moderate(context.Background(), input); err == nil || attempt.Outcome != OutcomeInvalid {
			t.Fatalf("phải coi là sai định dạng: %s", bad)
		}
	}
}

func TestDecide(t *testing.T) {
	pass := Criterion{Verdict: VerdictPass}
	cases := map[string]Verdict{
		"không đạt":                   {Name: pass, Description: Criterion{Verdict: VerdictFail, Note: "có số điện thoại"}, Images: pass},
		"không chắc":                  {Name: pass, Description: pass, Images: Criterion{Verdict: VerdictUnsure}},
		"nghiêm trọng dù mọi mục đạt": {Name: pass, Description: pass, Images: pass, Severe: true},
	}
	for name, verdict := range cases {
		if approved, notes := Decide(verdict); approved || len(notes) == 0 {
			t.Errorf("%s: không được tự duyệt", name)
		}
	}
}
