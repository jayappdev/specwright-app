package builtin

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// outlineOf outlines text as a file with the given extension and lists
// "kind qualified-name start-end" per definition.
func outlineOf(ext, text string) []string {
	var out []string
	for _, s := range outline(outlineLang("x"+ext), splitLines(text)) {
		out = append(out, fmt.Sprintf("%s %s %d-%d", s.Kind, s.Qualified(), s.Start, s.End))
	}
	return out
}

func sameList(t *testing.T, what string, got, want []string) {
	t.Helper()
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("%s:\ngot:\n  %s\nwant:\n  %s", what, strings.Join(got, "\n  "), strings.Join(want, "\n  "))
	}
}

func TestOutlineGo(t *testing.T) {
	src := `package shop

// Store keeps orders.
type Store struct {
	m map[string]int // { not a brace that counts
}

const limit = 3

var names = map[string]bool{
	"a": true,
}

func New() *Store { return &Store{} }

// Save stores an order.
func (s *Store) Save(id string) error {
	if id == "" {
		return errors.New("} in a string")
	}
	r := '{'
	_ = r
	return nil
}

type Reader interface {
	Read() string
}
`
	sameList(t, "go", outlineOf(".go", src), []string{
		"struct Store 4-6", "const limit 8-8", "var names 10-12", "func New 14-14", "method Store.Save 17-24", "interface Reader 26-28",
	})
}

func TestOutlineJavaAndTypeScript(t *testing.T) {
	java := `package com.acme;

/** Orders. */
@Service
public final class OrderService {
    private final Repo repo;

    public OrderService(Repo repo) {
        this.repo = repo;
    }

    /* Places one. */
    public Order place(String id) throws Exception {
        if (id == null) {
            throw new IllegalArgumentException("{");
        }
        return repo.find(id);
    }

    interface Hook { void run(); }
}
`
	sameList(t, "java", outlineOf(".java", java), []string{
		"class OrderService 5-21", "method OrderService.OrderService 8-10", "method OrderService.place 13-18", "interface OrderService.Hook 20-20",
	})
	ts := `import { x } from "y";

export class Cart {
  items: string[] = [];
  add(id: string): void {
    this.items.push(id);
  }
  async total(): Promise<number> {
    return 1;
  }
}

export function checkout(cart: Cart) {
  useEffect(() => {
    console.log("not a method");
  }, []);
  return cart;
}

export const pay = async (amount: number) => {
  return amount;
};

describe("cart", () => {
  it("adds", () => {});
});
`
	sameList(t, "ts", outlineOf(".ts", ts), []string{
		"class Cart 3-11", "method Cart.add 5-7", "method Cart.total 8-10", "func checkout 13-18", "func pay 20-22",
	})
}

func TestOutlineRust(t *testing.T) {
	src := `pub struct Order<'a> {
    id: &'a str,
}

impl<'a> Display for Order<'a> {
    fn fmt(&self, f: &mut Formatter) -> Result {
        write!(f, "{}", self.id)
    }
}

pub fn main() {
    let c = '{';
}
`
	sameList(t, "rust", outlineOf(".rs", src), []string{
		"struct Order 1-3", "impl Order 5-9", "func Order.fmt 6-8", "func main 11-13",
	})
}

func TestOutlinePythonAndRuby(t *testing.T) {
	py := `import os

class Store:
    """Keeps orders."""

    def __init__(self):
        self.items = []

    @property
    def size(self):
        # how many
        return len(self.items)


def main(
    argv,
):
    print(Store().size)
`
	sameList(t, "python", outlineOf(".py", py), []string{
		"class Store 3-12", "method Store.__init__ 6-7", "method Store.size 9-12", "func main 15-18",
	})
	rb := `module Shop
  class Cart
    def add(item)
      @items << item
    end

    def self.empty?
      true
    end
  end
end
`
	sameList(t, "ruby", outlineOf(".rb", rb), []string{
		"module Shop 1-11", "class Shop.Cart 2-10", "method Shop.Cart.add 3-5", "method Shop.Cart.self.empty? 7-9",
	})
}

func TestOutlineMarkdown(t *testing.T) {
	md := "# Guide\n\nIntro.\n\n## Install\n\nSteps.\n\n```sh\n# not a heading\n```\n\n## Use\n\nText.\n\n# Appendix\n"
	sameList(t, "markdown", outlineOf(".md", md), []string{
		"h1 Guide 1-15", "h2 Guide.Install 5-11", "h2 Guide.Use 13-15", "h1 Appendix 17-17",
	})
}

func TestReadOutlineAndSymbolTools(t *testing.T) {
	b, root := box(t)
	src := "package shop\n\n// Save stores it.\n// Twice.\nfunc (s *Store) Save() error {\n\treturn nil\n}\n\nfunc Load() {}\n"
	if err := os.WriteFile(filepath.Join(root, "store.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	out := call(t, b, "read_outline", map[string]any{"paths": []any{"store.go", "src/main/java/com/acme/Order.java"}})
	for _, want := range []string{"== store.go (9 lines, 2 definitions)", "5-7 method  func (s *Store) Save() error", "class   public final class Order", "read_symbol"} {
		if !strings.Contains(out, want) {
			t.Errorf("outline lacks %q:\n%s", want, out)
		}
	}
	out = call(t, b, "read_symbol", map[string]any{"path": "store.go", "symbol": "Save"})
	if !strings.Contains(out, "method Store.Save (lines 3-7 of 9)") || !strings.Contains(out, "3 | // Save stores it.") || !strings.Contains(out, "7 | }") || strings.Contains(out, "Load") {
		t.Errorf("read_symbol:\n%s", out)
	}
	out = call(t, b, "read_symbol", map[string]any{"path": "store.go", "symbol": "store.save", "include_docs": false})
	if !strings.Contains(out, "(lines 5-7 of 9)") {
		t.Errorf("case-insensitive, no docs:\n%s", out)
	}
	if _, err := b.Call(context.Background(), "read_symbol", map[string]any{"path": "store.go", "symbol": "Nope"}); err == nil || !strings.Contains(err.Error(), "Store.Save, Load") {
		t.Errorf("a missing symbol should list what there is: %v", err)
	}
	if _, err := b.Call(context.Background(), "read_outline", map[string]any{"path": "debug.log"}); err == nil || !strings.Contains(err.Error(), "no outline for .log") {
		t.Errorf("an unknown kind of file: %v", err)
	}
	if _, err := b.Call(context.Background(), "read_outline", map[string]any{"path": "../outside.go"}); err == nil {
		t.Error("a path outside the workspace must be refused")
	}
}
