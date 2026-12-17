// Copyright 2023-2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// SPDX-License-Identifier: MIT

// Package decodememo shares decoded JSON Schema resources between schema compilations.
//
// Building a validator compiles many schemas against the same document-level resource, and
// each compilation would otherwise decode that whole document again. A Memo lives for one
// schema cache warm-up: the validator installs it on its options, the compiler helpers decode
// through it, and the validator removes it when warming is done. It is not a cache: nothing
// invalidates an entry, so a Memo must not outlive the documents it was filled from unchanged.
package decodememo

import (
	"sync"

	"github.com/pb33f/go-yaml"
)

// Key identifies what a document-level JSON Schema resource was rendered from.
// Two resources with the same key must render to the same JSON, whichever bytes hold it.
type Key struct {
	Source  *yaml.Node // Root node of the parsed document. Held by the memo, so the address cannot be reused.
	Purpose uint64     // Rendering purpose; one document renders differently per purpose.
}

// Memo holds decoded resources by the document they were rendered from. It holds at most one
// decoded value per source document, purpose and preparation variant, however the rendered
// bytes are cached. Decoded values are shared between compilers and must be treated as
// read-only. A Memo is safe for concurrent use, and a nil Memo never holds anything.
type Memo struct {
	mu      sync.Mutex
	entries map[entryKey]any
}

type entryKey struct {
	key     Key
	variant uint8
}

// New creates an empty memo.
func New() *Memo {
	return &Memo{entries: make(map[entryKey]any)}
}

// Load returns the decoded resource for key and variant, if present. The variant says which
// rewrites the resource went through before it was decoded. A key without a source never matches.
func (m *Memo) Load(key Key, variant uint8) (any, bool) {
	if m == nil || key.Source == nil {
		return nil, false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	decoded, ok := m.entries[entryKey{key: key, variant: variant}]
	return decoded, ok
}

// Store records the decoded resource for key and variant. A key without a source is not stored.
func (m *Memo) Store(key Key, variant uint8, decoded any) {
	if m == nil || key.Source == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.entries == nil { // the zero value is usable
		m.entries = make(map[entryKey]any)
	}
	m.entries[entryKey{key: key, variant: variant}] = decoded
}

// Len returns the number of decoded resources held.
func (m *Memo) Len() int {
	if m == nil {
		return 0
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.entries)
}
