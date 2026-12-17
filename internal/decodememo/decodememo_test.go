// Copyright 2023-2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// SPDX-License-Identifier: MIT

package decodememo

import (
	"sync"
	"testing"

	"github.com/pb33f/go-yaml"
	"github.com/pb33f/testify/assert"
	"github.com/pb33f/testify/require"
)

// decodeKey returns a key for a new source document.
func decodeKey() Key {
	return Key{Source: &yaml.Node{Kind: yaml.DocumentNode}}
}

func TestMemo_StoreAndLoad(t *testing.T) {
	memo := New()
	key := decodeKey()
	decoded := map[string]any{"type": "string"}

	_, found := memo.Load(key, 0)
	assert.False(t, found, "an empty memo has nothing to return")
	assert.Zero(t, memo.Len())

	memo.Store(key, 0, decoded)

	loaded, found := memo.Load(key, 0)
	require.True(t, found)
	assert.Equal(t, decoded, loaded)
	assert.Equal(t, 1, memo.Len())

	// Overwriting replaces the decoded value.
	memo.Store(key, 0, "replaced")
	loaded, found = memo.Load(key, 0)
	require.True(t, found)
	assert.Equal(t, "replaced", loaded)
	assert.Equal(t, 1, memo.Len())
}

func TestMemo_VariantsAreSeparate(t *testing.T) {
	memo := New()
	key := decodeKey()

	memo.Store(key, 0, "plain")
	memo.Store(key, 1, "transformed")

	plain, found := memo.Load(key, 0)
	require.True(t, found)
	assert.Equal(t, "plain", plain)

	transformed, found := memo.Load(key, 1)
	require.True(t, found)
	assert.Equal(t, "transformed", transformed)

	_, found = memo.Load(key, 2)
	assert.False(t, found, "a variant that was never stored must miss")
	assert.Equal(t, 2, memo.Len())
}

func TestMemo_KeyedBySourceAndPurpose(t *testing.T) {
	memo := New()
	key := decodeKey()
	memo.Store(key, 0, "decoded")

	// An equal node that is not the same node is a different document.
	_, found := memo.Load(decodeKey(), 0)
	assert.False(t, found, "another document must miss")

	// The same document renders differently per purpose.
	_, found = memo.Load(Key{Source: key.Source, Purpose: key.Purpose + 1}, 0)
	assert.False(t, found, "another purpose of the same document must miss")

	// A key built again from the same document and purpose is the same resource.
	loaded, found := memo.Load(Key{Source: key.Source, Purpose: key.Purpose}, 0)
	require.True(t, found)
	assert.Equal(t, "decoded", loaded)
}

func TestMemo_NilMemoAndMissingSourceAreNoOps(t *testing.T) {
	var nilMemo *Memo
	key := decodeKey()

	assert.NotPanics(t, func() { nilMemo.Store(key, 0, "decoded") })
	_, found := nilMemo.Load(key, 0)
	assert.False(t, found)
	assert.Zero(t, nilMemo.Len())

	memo := New()
	memo.Store(Key{}, 0, "no source")
	memo.Store(Key{Purpose: 1}, 0, "no source")
	_, found = memo.Load(Key{}, 0)
	assert.False(t, found, "a resource without a source has no identity to key on")
	_, found = memo.Load(Key{Purpose: 1}, 0)
	assert.False(t, found, "a resource without a source has no identity to key on")
	assert.Zero(t, memo.Len())
}

func TestMemo_ZeroValueIsUsable(t *testing.T) {
	memo := &Memo{}
	key := decodeKey()

	_, found := memo.Load(key, 0)
	assert.False(t, found)
	assert.Zero(t, memo.Len())

	require.NotPanics(t, func() { memo.Store(key, 0, "decoded") })
	loaded, found := memo.Load(key, 0)
	require.True(t, found)
	assert.Equal(t, "decoded", loaded)
}

func TestMemo_ConcurrentUse(t *testing.T) {
	// Enough simultaneous writers that an unguarded map fails with "concurrent map writes"
	// even when the race detector is off.
	const workers, keysPerWorker, shared = 16, 2000, 64
	memo := New()
	sharedKeys := make([]Key, shared)
	for i := range sharedKeys {
		sharedKeys[i] = decodeKey()
	}

	start := make(chan struct{})
	var wg sync.WaitGroup
	for worker := 0; worker < workers; worker++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			for i := 0; i < keysPerWorker; i++ {
				memo.Store(decodeKey(), 0, worker)
				key := sharedKeys[i%shared]
				if _, found := memo.Load(key, 0); !found {
					memo.Store(key, 0, i%shared)
				}
				_ = memo.Len()
			}
		}()
	}
	close(start)
	wg.Wait()

	for i, key := range sharedKeys {
		loaded, found := memo.Load(key, 0)
		require.True(t, found)
		assert.Equal(t, i, loaded, "each document keeps its own entry")
	}
	assert.Equal(t, workers*keysPerWorker+shared, memo.Len())
}
