package rootd

import (
	"context"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// counting is a helper that answers each verb with how many times it's been asked, slowly.
type counting struct {
	mu    sync.Mutex
	asked map[string]int
}

func (c *counting) Call(ctx context.Context, req Request) (Response, error) {
	time.Sleep(10 * time.Millisecond)
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.asked == nil {
		c.asked = map[string]int{}
	}
	c.asked[req.Verb]++
	return Response{OK: true, Output: string(rune('0' + c.asked[req.Verb]))}, nil
}

func (c *counting) count(verb string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.asked[verb]
}

func TestKeptAnswersReadsFromMemory(t *testing.T) {
	c := &counting{}
	k := &Kept{Inner: c}
	ctx := context.Background()
	var wg sync.WaitGroup
	for range 10 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			k.Call(ctx, Request{Verb: "update-status"})
		}()
	}
	wg.Wait()
	if n := c.count("update-status"); n != 1 {
		t.Fatalf("asked %d times", n)
	}
	start := time.Now()
	if resp, _ := k.Call(ctx, Request{Verb: "update-status"}); resp.Output != "1" || time.Since(start) > 5*time.Millisecond {
		t.Fatalf("%q after %v", resp.Output, time.Since(start))
	}
	// Reads that aren't kept go to the helper each time, and change nothing.
	k.Call(ctx, Request{Verb: "resources"})
	k.Call(ctx, Request{Verb: "resources"})
	if c.count("resources") != 2 || c.count("update-status") != 1 {
		t.Fatal("resources was kept, or forgot update-status")
	}
}

func TestAChangeForgetsWhatItCanAlter(t *testing.T) {
	var changed []string
	var mu sync.Mutex
	c := &counting{}
	k := &Kept{Inner: c, Changed: func(verb string) {
		mu.Lock()
		changed = append(changed, verb)
		mu.Unlock()
	}}
	ctx := context.Background()
	k.Call(ctx, Request{Verb: "power-status"})
	k.Call(ctx, Request{Verb: "power-mode", Target: "2"})
	if resp, _ := k.Call(ctx, Request{Verb: "power-status"}); resp.Output != "2" {
		t.Fatalf("after a change, power-status said %q, from before it", resp.Output)
	}
	// Changed hears of an answer just after it's handed out, so give it a moment.
	heard := func() int {
		mu.Lock()
		defer mu.Unlock()
		n := 0
		for _, v := range changed {
			if v == "power-status" {
				n++
			}
		}
		return n
	}
	for deadline := time.Now().Add(time.Second); heard() < 2 && time.Now().Before(deadline); {
		time.Sleep(5 * time.Millisecond)
	}
	if n := heard(); n < 2 {
		t.Fatalf("Changed heard power-status %d times, want each new answer", n)
	}
	// A read with a target is the helper's to answer, and isn't kept.
	k.Call(ctx, Request{Verb: "power-status", Target: "x"})
	if c.count("power-status") != 3 {
		t.Fatalf("asked %d times", c.count("power-status"))
	}
}

func TestPersonChangesForgetOnlyApps(t *testing.T) {
	c := &counting{}
	k := &Kept{Inner: c}
	ctx := context.Background()
	k.Call(ctx, Request{Verb: "apps-shown"})
	k.Call(ctx, Request{Verb: "clock-status"})
	k.Call(ctx, Request{Verb: "person-start", Target: "chat/ana"})
	k.Call(ctx, Request{Verb: "apps-shown"})
	k.Call(ctx, Request{Verb: "clock-status"})
	if c.count("apps-shown") != 2 || c.count("clock-status") != 1 {
		t.Fatalf("apps-shown %d, clock-status %d", c.count("apps-shown"), c.count("clock-status"))
	}
	// The hourly sweep only makes them ask again, keeping the answer to serve meanwhile.
	k.Call(ctx, Request{Verb: "person-sweep"})
	start := time.Now()
	k.Call(ctx, Request{Verb: "apps-shown"})
	if time.Since(start) > 5*time.Millisecond {
		t.Fatal("the sweep made a page wait")
	}
}

// Checking an uploaded file puts it where update-status finds it, and discarding takes it away: the next read is
// the helper's, and nothing else is forgotten.
func TestAnUploadForgetsOnlyUpdates(t *testing.T) {
	c := &counting{}
	k := &Kept{Inner: c}
	ctx := context.Background()
	k.Call(ctx, Request{Verb: "clock-status"})
	for _, change := range []string{"update-upload-verify", "update-upload-discard"} {
		k.Call(ctx, Request{Verb: "update-status"})
		before := c.count("update-status")
		k.Call(ctx, Request{Verb: change})
		resp, _ := k.Call(ctx, Request{Verb: "update-status"})
		if want := string(rune('0' + before + 1)); resp.Output != want {
			t.Fatalf("after %s, update-status said %q, want %q", change, resp.Output, want)
		}
	}
	if n := c.count("clock-status"); n != 1 {
		t.Fatalf("an upload made clock-status asked %d times", n)
	}
}

func TestFreshAsksTheHelper(t *testing.T) {
	c := &counting{}
	k := &Kept{Inner: c}
	ctx := context.Background()
	k.Call(ctx, Request{Verb: "update-status"})
	if resp, _ := k.Call(Fresh(ctx), Request{Verb: "update-status"}); resp.Output != "2" {
		t.Fatalf("got %q", resp.Output)
	}
	// And keeps what it heard.
	if resp, _ := k.Call(ctx, Request{Verb: "update-status"}); resp.Output != "2" {
		t.Fatalf("got %q", resp.Output)
	}
}

func TestKeepWarmsAtStart(t *testing.T) {
	c := &counting{}
	k := &Kept{Inner: c}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go k.Keep(ctx, func() bool { return false })
	warm := func() bool {
		for verb := range Watched {
			if c.count(verb) == 0 {
				return false
			}
		}
		return true
	}
	deadline := time.Now().Add(2 * time.Second)
	for !warm() && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	for verb := range Watched {
		if c.count(verb) != 1 {
			t.Fatalf("%s asked %d times at start", verb, c.count(verb))
		}
	}
}

func TestUnderWay(t *testing.T) {
	for out, want := range map[string]bool{
		`{"busy":true}`:                                true,
		`{"busy":false,"fetch":null}`:                  false,
		`{"fetch":{"stack":"chat","step":"model"}}`:    true,
		`{"fetch":{"stack":"chat","step":"image"}}`:    true,
		`{"fetch":{"stack":"chat","step":"checking"}}`: true,
		`{"fetch":{"stack":"chat","step":"loading"}}`:  true,
		// A download that has finished stays in the answer, and isn't under way.
		`{"fetch":{"stack":"chat","step":"ready"}}`:   false,
		`{"fetch":{"stack":"chat","step":"failed"}}`:  false,
		`{"fetch":{"stack":"chat","step":"stopped"}}`: false,
		`{"fetch":null}`: false,
		`not json`:       false,
	} {
		if got := underWay(out); got != want {
			t.Fatalf("%s: got %v", out, got)
		}
	}
}

func TestAgeOfAKeptAnswer(t *testing.T) {
	k := &Kept{Inner: &counting{}}
	if k.Age("clock-status") != 0 || k.Age("resources") != 0 {
		t.Fatal("an answer not asked has an age")
	}
	k.Call(context.Background(), Request{Verb: "clock-status"})
	time.Sleep(20 * time.Millisecond)
	if age := k.Age("clock-status"); age < 20*time.Millisecond || age > time.Second {
		t.Fatal(age)
	}
}

// helperVerbs are the verbs patai-rootd answers: the cases of its switches on req.Verb, and what it compares req.Verb
// with.
func helperVerbs(t *testing.T) []string {
	t.Helper()
	dir := filepath.Join("..", "..", "cmd", "patai-rootd")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	isVerb := func(e ast.Expr) bool {
		sel, ok := e.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "Verb" {
			return false
		}
		id, ok := sel.X.(*ast.Ident)
		return ok && id.Name == "req"
	}
	found := map[string]bool{}
	add := func(e ast.Expr) {
		if lit, ok := e.(*ast.BasicLit); ok && lit.Kind == token.STRING {
			verb, _ := strconv.Unquote(lit.Value)
			found[verb] = true
		}
	}
	fset := token.NewFileSet()
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".go") || strings.HasSuffix(entry.Name(), "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, filepath.Join(dir, entry.Name()), nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(file, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.SwitchStmt:
				if n.Tag != nil && isVerb(n.Tag) {
					for _, stmt := range n.Body.List {
						for _, e := range stmt.(*ast.CaseClause).List {
							add(e)
						}
					}
				}
			case *ast.BinaryExpr:
				if (n.Op == token.EQL || n.Op == token.NEQ) && isVerb(n.X) {
					add(n.Y)
				}
			}
			return true
		})
	}
	verbs := make([]string, 0, len(found))
	for verb := range found {
		verbs = append(verbs, verb)
	}
	slices.Sort(verbs)
	return verbs
}

// Every verb the helper answers says what it does to the kept reads, once, and nothing is said of a verb it doesn't
// answer: a change taken for a read would leave a page, or a decision, an answer from before it.
func TestEveryVerbIsClassified(t *testing.T) {
	verbs := helperVerbs(t)
	if len(verbs) < 60 {
		t.Fatalf("found only %d of the helper's verbs: %v", len(verbs), verbs)
	}
	classes := map[string][]string{}
	for verb := range keptFor {
		classes[verb] = append(classes[verb], "kept")
	}
	for verb := range reads {
		classes[verb] = append(classes[verb], "reads")
	}
	for verb := range changes {
		classes[verb] = append(classes[verb], "changes")
	}
	for verb := range staleBy {
		classes[verb] = append(classes[verb], "staleBy")
	}
	for _, verb := range verbs {
		switch in := classes[verb]; len(in) {
		case 0:
			t.Errorf("%s isn't classified: say in kept.go whether it's a read or what it changes", verb)
		case 1:
		default:
			t.Errorf("%s is in %v", verb, in)
		}
	}
	for verb := range classes {
		if !slices.Contains(verbs, verb) {
			t.Errorf("kept.go names %s, which the helper doesn't answer", verb)
		}
	}
	for verb, alters := range changes {
		for _, read := range alters {
			if _, ok := keptFor[read]; !ok {
				t.Errorf("%s alters %s, which isn't kept", verb, read)
			}
		}
	}
	for verb, touches := range staleBy {
		for _, read := range touches {
			if _, ok := keptFor[read]; !ok {
				t.Errorf("%s touches %s, which isn't kept", verb, read)
			}
		}
	}
}

// A verb with no class, the reads' list or one missing anyway, forgets everything.
func TestAnUnknownChangeForgetsEverything(t *testing.T) {
	c := &counting{}
	k := &Kept{Inner: c}
	ctx := context.Background()
	k.Call(ctx, Request{Verb: "clock-status"})
	k.Call(ctx, Request{Verb: "no-such-verb"})
	if resp, _ := k.Call(ctx, Request{Verb: "clock-status"}); resp.Output != "2" {
		t.Fatalf("after an unknown verb, clock-status said %q", resp.Output)
	}
}
