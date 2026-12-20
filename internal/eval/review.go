package eval

import (
	"bufio"
	"fmt"
	"io"
	"strings"
)

// ReviewDecision is one review action.
type ReviewDecision struct {
	ID       string
	Accept   bool
	Question string
	Reviewer string
}

// ApplyReviews updates reviewed flags. Rejected cases stay in the file with reviewed:false and a rejected tag.
func ApplyReviews(ds Dataset, decisions []ReviewDecision) Dataset {
	by := map[string]ReviewDecision{}
	for _, d := range decisions {
		by[d.ID] = d
	}
	trueVal, falseVal := true, false
	for i, c := range ds.Cases {
		d, ok := by[c.ID]
		if !ok {
			continue
		}
		if d.Question != "" {
			c.Question = d.Question
		}
		c.Reviewer = d.Reviewer
		if d.Accept {
			c.Reviewed = &trueVal
			c.Tags = removeTag(c.Tags, "rejected")
		} else {
			c.Reviewed = &falseVal
			if !hasTag(c.Tags, "rejected") {
				c.Tags = append(c.Tags, "rejected")
			}
		}
		ds.Cases[i] = c
	}
	return ds
}

func hasTag(tags []string, want string) bool {
	for _, t := range tags {
		if t == want {
			return true
		}
	}
	return false
}

func removeTag(tags []string, drop string) []string {
	var out []string
	for _, t := range tags {
		if t != drop {
			out = append(out, t)
		}
	}
	return out
}

// ReviewInteractive walks unreviewed cases. Commands: a accept, r reject, e edit, s skip, q quit.
func ReviewInteractive(in io.Reader, out io.Writer, ds Dataset, corpus, reviewer string) (Dataset, error) {
	sc := bufio.NewScanner(in)
	var decisions []ReviewDecision
	for _, c := range ds.Cases {
		if c.IsReviewed() {
			continue
		}
		passage, err := SourcePassage(corpus, c)
		if err != nil {
			passage = "(source unavailable: " + err.Error() + ")"
		}
		if _, err := fmt.Fprintf(out, "\ncase %s\nquestion: %s\nsource:\n%s\n[a]ccept [r]eject [e]dit [s]kip [q]uit: ", c.ID, c.Question, passage); err != nil {
			return ApplyReviews(ds, decisions), err
		}
		if !sc.Scan() {
			break
		}
		cmd := strings.TrimSpace(strings.ToLower(sc.Text()))
		switch cmd {
		case "q", "quit":
			return ApplyReviews(ds, decisions), sc.Err()
		case "s", "skip", "":
			continue
		case "a", "accept", "y", "yes":
			decisions = append(decisions, ReviewDecision{ID: c.ID, Accept: true, Reviewer: reviewer})
		case "r", "reject", "n", "no":
			decisions = append(decisions, ReviewDecision{ID: c.ID, Accept: false, Reviewer: reviewer})
		case "e", "edit":
			if _, err := fmt.Fprint(out, "new question: "); err != nil {
				return ApplyReviews(ds, decisions), err
			}
			if !sc.Scan() {
				return ApplyReviews(ds, decisions), sc.Err()
			}
			q := strings.TrimSpace(sc.Text())
			decisions = append(decisions, ReviewDecision{ID: c.ID, Accept: true, Question: q, Reviewer: reviewer})
		default:
			if _, err := fmt.Fprintf(out, "unknown command %q; skipped\n", cmd); err != nil {
				return ApplyReviews(ds, decisions), err
			}
		}
	}
	return ApplyReviews(ds, decisions), sc.Err()
}
