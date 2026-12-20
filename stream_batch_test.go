package main

import (
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func TestReplyBurst(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var got []event
		b := replyBatch{send: func(e event) { got = append(got, e) }, interval: 50 * time.Millisecond}
		b.push(event{Kind: "phase", Text: "Thinking"})
		b.push(event{Kind: "token", Text: "First"})
		for range 5000 {
			b.push(event{Kind: "token", Text: "ž"})
		}
		if len(got) != 2 || got[1].Text != "First" {
			t.Fatal("first token or burst not handled")
		}
		time.Sleep(55 * time.Millisecond)
		synctest.Wait()
		if len(got) != 3 || got[2].Text != strings.Repeat("ž", 5000) {
			t.Fatal("burst not drained during pause")
		}
		b.push(event{Kind: "token", Text: "End"})
		b.finish()
		time.Sleep(time.Second)
		synctest.Wait()
		if len(got) != 4 || got[3].Text != "End" {
			t.Fatal("lost or repeated tail")
		}
	})
}
