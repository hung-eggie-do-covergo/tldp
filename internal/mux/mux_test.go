package mux

import (
	"testing"

	"github.com/hung-eggie-do-covergo/tldp/internal/test"
)

func TestTheNewRexBlockIsNotTheAnchor(t *testing.T) {
	test.Equal(t, created(`{"anchor_id":"block:agent","block_ids":["block:new"]}`, "block_ids", 0), "block:new")
	test.Equal(t, created(`{"block_ids":[]}`, "block_ids", 0), "")
	test.Equal(t, created("oops", "block_ids", 0), "")
}
