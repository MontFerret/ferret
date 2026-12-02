package diagnostics

import (
	"github.com/antlr4-go/antlr/v4"
)

// TokenHistory retains a bounded sequence of parser tokens. Consecutive tokens
// with the same source position and token type are stored only once. Iteration
// visits retained tokens from oldest to newest.
type TokenHistory struct {
	head *TokenNode
	tail *TokenNode
	size int
	cap  int
}

// NewTokenHistory creates a token history retaining at most cap tokens. A
// non-positive capacity retains no tokens.
func NewTokenHistory(cap int) *TokenHistory {
	return &TokenHistory{cap: cap}
}

// Size reports the number of tokens currently retained.
func (h *TokenHistory) Size() int {
	return h.size
}

// Add appends token unless it duplicates the newest token by source position
// and token type. A nil token is ignored.
func (h *TokenHistory) Add(token antlr.Token) {
	if token == nil || h.cap <= 0 {
		return
	}

	// Avoid adding the same token twice in a row (by position, not just text)
	if h.head != nil {
		last := h.head.token

		if last.GetStart() == token.GetStart() &&
			last.GetStop() == token.GetStop() &&
			last.GetTokenType() == token.GetTokenType() {
			return
		}
	}

	node := &TokenNode{token: token}

	if h.head != nil {
		node.prev = h.head
		h.head.next = node
	}

	h.head = node

	if h.tail == nil {
		h.tail = node
	}

	h.size++

	if h.size > h.cap {
		// Remove oldest
		h.tail = h.tail.next

		if h.tail != nil {
			h.tail.prev = nil
		}

		h.size--
	}
}

// Last returns the newest retained token, or nil when the history is empty.
func (h *TokenHistory) Last() *TokenNode {
	if h.head == nil {
		return nil
	}

	return h.head
}

// Iterate calls yield for each retained token from oldest to newest. Returning
// false stops iteration immediately.
func (h *TokenHistory) Iterate(yield func(token antlr.Token) bool) {
	curr := h.tail

	for curr != nil {
		if !yield(curr.token) {
			break
		}

		curr = curr.next
	}
}
