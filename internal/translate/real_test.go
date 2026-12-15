package translate

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/btelolabs/btelo-forge/internal/ai"
)

// TestRealModelTranslates asks real models of this computer for words in their lines and shows what they answer and
// how long they take. FORGE_AI_CACHE names a folder where the app has the models and their engine (its cache folder's
// ai folder), FORGE_TRANSLATE_MODELS the models' ids, separated by commas; it is skipped otherwise, as both are large
// downloads.
func TestRealModelTranslates(t *testing.T) {
	dir, ids := os.Getenv("FORGE_AI_CACHE"), os.Getenv("FORGE_TRANSLATE_MODELS")
	if dir == "" || ids == "" {
		t.Skip("set FORGE_AI_CACHE and FORGE_TRANSLATE_MODELS to run against real models")
	}
	cases := []struct {
		word, line string
		into       string
		want       []string // one of these is in the meaning here
	}{
		{"fleeting", "He caught a fleeting glimpse of her in the crowd.", "zh-Hans", []string{"短暂", "一瞥", "转瞬", "瞬", "匆匆", "飞逝"}},
		{"bank", "We sat on the bank of the river and watched the boats.", "zh-Hans", []string{"岸", "河堤", "堤"}},
		{"bank", "She deposited the cheque at the bank on Monday.", "zh-Hans", []string{"银行"}},
		{"deployed", "The new version was deployed to production last night.", "zh-Hans", []string{"部署", "发布", "上线"}},
		{"评", "我们需要评估这个项目的风险。", "zh-Hans", []string{"assess", "evaluat", "apprais"}},
		{"Schadenfreude", "Er spürte eine gewisse Schadenfreude.", "zh-Hans", []string{"幸灾乐祸"}},
		{"ubiquitous", "Smartphones have become ubiquitous in modern life.", "en", []string{"everywhere", "widespread", "common", "present"}},
	}
	cfg := ai.DefaultConfig()
	rt := ai.NewRuntime(dir, nil)
	defer rt.Close()
	for _, id := range strings.Split(ids, ",") {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		began := time.Now()
		ep, err := rt.Ensure(ctx, cfg, id, "")
		if err != nil {
			cancel()
			t.Fatalf("%s: %v", id, err)
		}
		t.Logf("%s loaded in %v", id, time.Since(began).Round(time.Millisecond))
		right := 0
		for _, c := range cases {
			line := c.line
			r := Request{Word: c.word, Line: line, Index: strings.Index(line, c.word), Into: Find(c.into)}
			began := time.Now()
			var first time.Duration
			var text strings.Builder
			_, err := ep.Chat(ctx, r.Messages(), Options(), func(ch ai.Chunk) {
				if first == 0 && ch.Text != "" {
					first = time.Since(began)
				}
				text.WriteString(ch.Text)
			})
			if err != nil {
				time.Sleep(500 * time.Millisecond) // the runtime sees the engine stop
				t.Fatalf("%s %s: %v; the model is %+v", id, c.word, err, rt.Status(id))
			}
			e := Parse(text.String())
			ok := false
			for _, w := range c.want {
				ok = ok || strings.Contains(strings.ToLower(e.Here+" "+e.Word), strings.ToLower(w))
			}
			if c.word == "评" {
				ok = ok && strings.Contains(e.Word, "评估") // the whole word the character is part of
			}
			if ok && e.Word != "" && e.Here != "" {
				right++
			}
			t.Logf("%s %q first %v all %v ok=%v\n  WORD %q\n  HERE %q\n  ALSO %q", id, c.word, first.Round(time.Millisecond),
				time.Since(began).Round(time.Millisecond), ok, e.Word, e.Here, e.Also)
		}
		t.Logf("%s: %d of %d right", id, right, len(cases))
		rt.Unload(id)
		cancel()
	}
}
