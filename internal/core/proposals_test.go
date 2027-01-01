package core

import (
	"reflect"
	"testing"

	"github.com/gxmas/conflux/internal/eventlog"
	"github.com/gxmas/conflux/internal/model"
)

// proposalUnit is testUnit plus p, an item proposed during the run, in repo
// "lib" after a.
func proposalUnit() *model.Unit {
	u := testUnit()
	u.Items["p"] = &model.Item{ID: "p", Repo: "lib", DependsOn: []string{"a"}, Proposed: true}
	return u
}

func proposed(id, title string, by ...string) eventlog.Event {
	return ev(EvItemProposed, "", ItemProposedData{ID: id, Title: title, By: by})
}

func added(id string) eventlog.Event {
	return ev(EvItemAdded, id, ItemAddedData{ID: id})
}

func askedProposal(qid, proposal string) eventlog.Event {
	return ev(EvQuestionAsked, "", QuestionAskedData{ID: qid, Proposal: proposal, Text: "add?", Options: []string{AnswerAccept, AnswerReject}})
}

func mustApply(t *testing.T, s *RunState, events []eventlog.Event) {
	t.Helper()
	if err := applyAll(s, events); err != nil {
		t.Fatal(err)
	}
}

// TestProposalAcceptedJoinsGraph: a proposed item has no status until
// item.added; a second proposer replaces By; the question takes only its
// options; after accept, item.added blocks p until a merges.
func TestProposalAcceptedJoinsGraph(t *testing.T) {
	s := NewRun("r1", proposalUnit())
	if _, ok := s.Items["p"]; ok {
		t.Fatal("proposed item has a status before item.added")
	}
	mustApply(t, s, one(proposed("p", "P", "b"), proposed("p", "P", "b", "c"), askedProposal("Q-1", "p")))
	if err := s.CheckAnswer(QuestionAnsweredData{ID: "Q-1", Answer: "maybe"}); err == nil {
		t.Error("CheckAnswer accepted an answer that is not an option")
	}
	if s.UnitState() != UnitInProgress {
		t.Errorf("unit %s", s.UnitState())
	}
	mustApply(t, s, one(answered("Q-1", AnswerAccept), added("p")))
	want := &Proposal{ID: "p", Title: "P", By: []string{"b", "c"}, QuestionID: "Q-1", Added: true}
	if got := s.Proposals["p"]; !reflect.DeepEqual(got, want) {
		t.Errorf("proposal = %+v, want %+v", got, want)
	}
	if st := s.Items["p"].State; st != ItemBlocked {
		t.Fatalf("p is %s, want blocked", st)
	}
	mustApply(t, s, toMerged("lib", "a"))
	if st := s.Items["p"].State; st != ItemReady {
		t.Errorf("p is %s after a merged, want ready", st)
	}
}

// TestProposalAddedWithoutQuestion: auto-add records item.added right
// after item.proposed.
func TestProposalAddedWithoutQuestion(t *testing.T) {
	s := NewRun("r1", proposalUnit())
	mustApply(t, s, seq(toMerged("lib", "a"), one(proposed("p", "P", "b"), added("p"))))
	if st := s.Items["p"].State; st != ItemReady {
		t.Errorf("p is %s, want ready", st)
	}
}

func TestImpossibleProposals(t *testing.T) {
	asked := one(proposed("p", "P", "b"), askedProposal("Q-1", "p"))
	tests := []struct {
		name    string
		prelude []eventlog.Event
		event   eventlog.Event
	}{
		{"proposal without proposer", nil, proposed("p", "P")},
		{"proposal without title", nil, proposed("p", "", "b")},
		{"proposal with an item's ID", nil, proposed("a", "A", "b")},
		{"same title, other ID", one(proposed("p", "P", "b")), proposed("q", "P", "c")},
		{"same ID, other title", one(proposed("p", "P", "b")), proposed("p", "Q", "c")},
		{"question about an unknown proposal", nil, askedProposal("Q-1", "p")},
		{"proposal question naming an item", one(proposed("p", "P", "b")),
			ev(EvQuestionAsked, "", QuestionAskedData{ID: "Q-1", Item: "a", Proposal: "p", Options: []string{AnswerAccept}})},
		{"second question about a proposal", asked, askedProposal("Q-2", "p")},
		{"answer that is not an option", asked, answered("Q-1", "maybe")},
		{"added without a proposal", nil, added("p")},
		{"added while the question is open", asked, added("p")},
		{"added after reject", append(asked, answered("Q-1", AnswerReject)), added("p")},
		{"added twice", one(proposed("p", "P", "b"), added("p")), added("p")},
		{"added without the item in the unit", one(proposed("q", "Q", "b")), added("q")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := NewRun("r1", proposalUnit())
			mustApply(t, s, tt.prelude)
			before := snapshot(t, s)
			if err := Apply(s, tt.event); err == nil {
				t.Fatal("Apply succeeded, want an error")
			}
			if after := snapshot(t, s); after != before {
				t.Errorf("state changed on error:\nbefore %s\nafter  %s", before, after)
			}
		})
	}
}
