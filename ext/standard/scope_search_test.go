package standard_test

import (
	"context"
	"hash/fnv"
	"strings"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	embedv1 "pocketone.dev/ext/contracts/llm/embed/v1"
	searchv1 "pocketone.dev/ext/contracts/llm/search/v1"
	llmcalltypesv1 "pocketone.dev/ext/contracts/types/llm/call/v1"
	"pocketone.dev/ext/extkit"
	"pocketone.dev/ext/standard"
)

// wordEmbed is llm.embed/v1 without a model: a vector counts a text's words.
type wordEmbed struct{}

func (wordEmbed) Name() string { return "word-embed" }
func (wordEmbed) Contracts() extkit.Contracts {
	return extkit.Contracts{Implements: extkit.IDs("llm.embed/v1")}
}
func (x wordEmbed) Register(app core.App, _ extkit.Config) error {
	embedv1.Contract.Provide(app, x)
	return nil
}
func (wordEmbed) Embed(_ context.Context, _ extkit.Auth, in embedv1.EmbedInput) (embedv1.Result, error) {
	res := embedv1.Result{Model: in.Model}
	for _, text := range in.Input {
		v := make([]float64, 64)
		for _, w := range strings.Fields(strings.ToLower(text)) {
			h := fnv.New32a()
			h.Write([]byte(w))
			v[h.Sum32()%64]++
		}
		res.Vectors = append(res.Vectors, v)
	}
	return res, nil
}
func (wordEmbed) Models(context.Context, extkit.Auth, llmcalltypesv1.ModelsInput) (llmcalltypesv1.Models, error) {
	return llmcalltypesv1.Models{Models: []llmcalltypesv1.ModelInfo{{ID: "p/cheap", Provider: "p", Kinds: []string{"embed"}}}}, nil
}

// A search for the signed-in account (viewer: e.auth) finds only what its limited token may see.
func TestLimitSearch(t *testing.T) {
	limitsSet = func() *standard.Set {
		s := standard.New()
		s.Add(wordEmbed{})
		s.Providers = extkit.Choices{"llm.embed/v1": "word-embed"}
		return s
	}
	defer func() { limitsSet = standard.New }()
	p := newLimits(t, limitsHooks+`
	routerAdd('GET', '/report/ask', async (e) => {
		const r = await $llm.search.searchAsync({ buckets: ['notes'], query: 'fox', viewer: e.auth })
		return e.json(200, { found: r.results.length })
	})`)
	ed := p.account("users", "e@example.com", "editor")
	p.posts.Fields.Add(&core.TextField{Name: "body"})
	p.save(p.posts)
	p.rec("posts", map[string]any{"title": "plan", "body": "a fox plan"})
	s, ctx := searchv1.Contract.Must(p.app), context.Background()
	if _, err := s.Ensure(ctx, extkit.Internal, searchv1.EnsureInput{Name: "notes"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Follow(ctx, extkit.Internal, searchv1.FollowInput{Bucket: "notes", Collection: "posts", Fields: []string{"title", "body"}}); err != nil {
		t.Fatal(err)
	}
	ask := func(bearer string) string {
		_, b := p.call(bearer, "GET", "/report/ask", "")
		return b
	}
	for i := 0; !strings.Contains(ask(p.session(ed)), `"found":1`); i++ { // it's embedded in the background
		if i == 40 {
			t.Fatal(ask(p.session(ed)))
		}
		time.Sleep(200 * time.Millisecond)
	}
	for bearer, want := range map[string]string{
		p.token(ed, "report"): `"found":0`, p.token(ed, "report", "posts:all"): `"found":1`, p.session(p.account("users", "p@example.com")): `"found":0`,
	} {
		if b := ask(bearer); !strings.Contains(b, want) {
			t.Errorf("want %s: %s", want, b)
		}
	}
}
