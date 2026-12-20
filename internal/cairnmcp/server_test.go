package cairnmcp

import "testing"

func TestPathFromURI(t *testing.T) {
	t.Parallel()
	got, err := PathFromURI(DocURI("payments.md"))
	if err != nil || got != "payments.md" {
		t.Fatalf("got %q err=%v", got, err)
	}
	if _, err := PathFromURI("cairn://doc/../secret"); err == nil {
		t.Fatal("expected traversal reject")
	}
	if _, err := PathFromURI("file:///etc/passwd"); err == nil {
		t.Fatal("expected scheme reject")
	}
}
