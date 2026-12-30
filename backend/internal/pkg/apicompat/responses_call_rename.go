package apicompat

import (
	"bytes"
	"encoding/json"
	"sort"
	"strconv"
	"strings"

	"github.com/tidwall/gjson"
)

type trackedCall struct {
	seq      int
	callID   string
	slot     string
	call, id gjson.Result
}

// RenameDuplicateResponsesCallIDs fixes only repeated tool IDs and their paired
// outputs in native Responses history. Patch the original JSON spans so prefix
// caching, opaque reasoning, media and large numbers survive byte-for-byte.
func RenameDuplicateResponsesCallIDs(body []byte) []byte {
	if !bytes.Contains(body, []byte("call_")) && !bytes.Contains(body, []byte("\\u")) {
		return body
	}
	if !json.Valid(body) {
		return body
	}
	input := gjson.GetBytes(body, "input")
	if !input.IsArray() {
		return body
	}

	var hits []trackedCall
	collectTrackedCalls(input, &hits)
	if len(hits) < 2 {
		return body
	}
	renames := planCallRenames(hits)
	if len(renames) == 0 {
		return body
	}

	type patch struct {
		offset, end int
		value       []byte
	}
	patches := make([]patch, 0, len(renames))
	for seq, plan := range renames {
		hit := hits[seq]
		encoded, err := json.Marshal(plan.newID)
		if err != nil {
			return body
		}
		for _, field := range []gjson.Result{hit.call, hit.id} {
			if field.Type != gjson.String || strings.TrimSpace(field.Str) != plan.origID {
				continue
			}
			start, end := field.Index, field.Index+len(field.Raw)
			if start <= 0 || end > len(body) || string(body[start:end]) != field.Raw {
				return body
			}
			patches = append(patches, patch{start, end, encoded})
		}
	}
	sort.Slice(patches, func(i, j int) bool { return patches[i].offset < patches[j].offset })
	out := make([]byte, 0, len(body)+len(patches)*6)
	cursor := 0
	for _, edit := range patches {
		if edit.offset < cursor {
			return body
		}
		out = append(out, body[cursor:edit.offset]...)
		out = append(out, edit.value...)
		cursor = edit.end
	}
	return append(out, body[cursor:]...)
}

func collectTrackedCalls(items gjson.Result, hits *[]trackedCall) {
	items.ForEach(func(_, item gjson.Result) bool {
		if item.IsArray() {
			collectTrackedCalls(item, hits)
			return true
		}
		if !item.IsObject() {
			return true
		}
		kind := strings.TrimSpace(item.Get("type").Str)
		if kind != "" && kind != "message" && kind != "reasoning" {
			call, id := item.Get("call_id"), item.Get("id")
			value := strings.TrimSpace(call.Str)
			if value == "" && strings.HasPrefix(strings.TrimSpace(id.Str), "call_") {
				value = strings.TrimSpace(id.Str)
			}
			if value != "" {
				slot := "call"
				if strings.Contains(kind, "output") {
					slot = "output"
				}
				*hits = append(*hits, trackedCall{seq: len(*hits), callID: value, slot: slot, call: call, id: id})
			}
		}
		if content := item.Get("content"); content.IsArray() {
			collectTrackedCalls(content, hits)
		}
		return true
	})
}

type callRenameTarget struct {
	origID string
	newID  string
}

type callIDOccurrenceGroup struct {
	items     []trackedCall
	callCount int
	outCount  int
}

func planCallRenames(hits []trackedCall) map[int]callRenameTarget {
	groups := make(map[string]*callIDOccurrenceGroup, len(hits))
	order := make([]string, 0, len(hits))
	hasDup := false
	for _, hit := range hits {
		g := groups[hit.callID]
		if g == nil {
			g = &callIDOccurrenceGroup{}
			groups[hit.callID] = g
			order = append(order, hit.callID)
		}
		g.items = append(g.items, hit)
		if hit.slot == "output" {
			g.outCount++
			if g.outCount > 1 {
				hasDup = true
			}
		} else {
			g.callCount++
			if g.callCount > 1 {
				hasDup = true
			}
		}
	}
	if !hasDup {
		return nil
	}

	usedIDs := make(map[string]struct{}, len(hits)*2)
	for _, hit := range hits {
		usedIDs[hit.callID] = struct{}{}
		if itemID := strings.TrimSpace(hit.id.Str); itemID != "" {
			usedIDs[itemID] = struct{}{}
		}
	}

	renames := make(map[int]callRenameTarget)
	for _, origID := range order {
		g := groups[origID]
		if g.callCount <= 1 && g.outCount <= 1 {
			continue
		}
		firstUsed := false
		suffix := 2
		allocID := func() string {
			if !firstUsed {
				firstUsed = true
				return origID
			}
			for {
				candidate := origID + "_dup" + strconv.Itoa(suffix)
				suffix++
				if _, exists := usedIDs[candidate]; !exists {
					usedIDs[candidate] = struct{}{}
					return candidate
				}
			}
		}
		// Pair outputs to pending calls in appearance-order FIFO so an orphaned
		// leading output cannot steal a subsequent valid call's pairing.
		pendingCalls := make([]string, 0, g.callCount)
		for _, hit := range g.items {
			var assigned string
			if hit.slot == "output" {
				if len(pendingCalls) > 0 {
					assigned = pendingCalls[0]
					pendingCalls = pendingCalls[1:]
				} else {
					assigned = allocID()
				}
			} else {
				assigned = allocID()
				pendingCalls = append(pendingCalls, assigned)
			}
			if assigned != origID {
				renames[hit.seq] = callRenameTarget{origID: origID, newID: assigned}
			}
		}
	}
	return renames
}
