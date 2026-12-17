// Copyright 2023-2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// SPDX-License-Identifier: MIT

package validator

import (
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"

	"github.com/pb33f/go-yaml"
	"github.com/pb33f/libopenapi"
	"github.com/pb33f/testify/assert"
	"github.com/pb33f/testify/require"

	"github.com/pb33f/libopenapi-validator/cache"
	"github.com/pb33f/libopenapi-validator/config"
	"github.com/pb33f/libopenapi-validator/errors"
	"github.com/pb33f/libopenapi-validator/internal/decodememo"
	"github.com/pb33f/libopenapi-validator/schema_validation"
)

// decodeMemoTestSpec has four body schemas (two requests, two responses) that all keep
// refs after rendering, so each of them compiles against the whole rendered document.
// Owner has a required readOnly and a required writeOnly property, so the document renders
// differently for requests and for responses: a decoded document used for the wrong one of
// the two gives wrong validation results.
func decodeMemoTestSpec(version string) []byte {
	nickname := `type: [string, "null"]`
	if strings.HasPrefix(version, "3.0") {
		nickname = "type: string\n          nullable: true"
	}
	return []byte(fmt.Sprintf(`openapi: %s
info:
  title: decode memo
  version: 1.0.0
paths:
  /pets:
    post:
      requestBody:
        required: true
        content:
          application/json:
            schema:
              $ref: '#/components/schemas/Pet'
      responses:
        '200':
          description: OK
          content:
            application/json:
              schema:
                $ref: '#/components/schemas/Pet'
  /owners:
    post:
      requestBody:
        required: true
        content:
          application/json:
            schema:
              $ref: '#/components/schemas/Owner'
      responses:
        '200':
          description: OK
          content:
            application/json:
              schema:
                $ref: '#/components/schemas/Owner'
components:
  schemas:
    Pet:
      type: object
      required: [name]
      properties:
        name:
          type: string
          minLength: 2
        friend:
          $ref: '#/components/schemas/Pet'
    Owner:
      type: object
      required: [pets, id, secret]
      properties:
        id:
          type: integer
          readOnly: true
        secret:
          type: string
          writeOnly: true
        nickname:
          %s
        pets:
          type: array
          items:
            $ref: '#/components/schemas/Pet'
`, version, nickname))
}

func newDecodeMemoTestValidator(t *testing.T, version string, opts ...config.Option) *validator {
	t.Helper()
	doc, err := libopenapi.NewDocument(decodeMemoTestSpec(version))
	require.NoError(t, err)
	v, errs := NewValidator(doc, opts...)
	require.Empty(t, errs)
	return v.(*validator)
}

// memoSpyCache records the memo that is installed on the options each time warming stores a
// compiled schema.
type memoSpyCache struct {
	cache.SchemaCache
	options *config.ValidationOptions
	seen    []*decodememo.Memo
}

func (c *memoSpyCache) Store(key uint64, value *cache.SchemaCacheEntry) {
	c.seen = append(c.seen, c.options.ResourceDecodeMemo)
	c.SchemaCache.Store(key, value)
}

// warmDecodeMemoTestSpec warms the schema caches the way NewValidator does and returns the
// options and the one memo that warming used. The memo is no longer installed by then, but it
// still holds what warming decoded.
func warmDecodeMemoTestSpec(t *testing.T, version string, opts ...config.Option) (*config.ValidationOptions, *decodememo.Memo) {
	t.Helper()
	doc, err := libopenapi.NewDocument(decodeMemoTestSpec(version))
	require.NoError(t, err)
	model, err := doc.BuildV3Model()
	require.NoError(t, err)

	options := config.NewValidationOptions(opts...)
	spy := &memoSpyCache{SchemaCache: options.SchemaCache, options: options}
	options.SchemaCache = spy

	warmSchemaCaches(&model.Model, options)

	require.Len(t, spy.seen, 4, "all four body schemas should have been compiled")
	require.NotNil(t, spy.seen[0], "a memo should be installed while warming")
	for _, memo := range spy.seen {
		require.Same(t, spy.seen[0], memo, "one memo should serve the whole warm-up")
	}
	return options, spy.seen[0]
}

func TestCacheWarming_DecodeMemoLivesOnlyWhileWarming(t *testing.T) {
	options, memo := warmDecodeMemoTestSpec(t, "3.1.0")

	// Warming went through the document-resource path ...
	assert.Equal(t,
		schemaResourceCacheEntryCount(options.SchemaResourceCache),
		memo.Len(),
		"one decoded document per rendered resource")

	// ... and the decoded documents were released when it finished.
	assert.Nil(t, options.ResourceDecodeMemo)
}

func TestCacheWarming_DecodeMemoIsDroppedAfterNewValidator(t *testing.T) {
	v := newDecodeMemoTestValidator(t, "3.1.0")

	assert.Equal(t, 4, schemaCacheEntryCount(v.options.SchemaCache))
	assert.Positive(t, schemaResourceCacheEntryCount(v.options.SchemaResourceCache))
	assert.Nil(t, v.options.ResourceDecodeMemo)
}

func TestCacheWarming_DecodeMemoIsAlwaysNew(t *testing.T) {
	// Nothing invalidates a memo's entries, so warming must not pick up one that is already
	// on the options: it could hold documents decoded from an earlier state of the model.
	stale := decodememo.New()
	withStaleMemo := func(o *config.ValidationOptions) { o.ResourceDecodeMemo = stale }

	options, memo := warmDecodeMemoTestSpec(t, "3.1.0", withStaleMemo)
	assert.NotSame(t, stale, memo)
	assert.Positive(t, memo.Len())
	assert.Nil(t, options.ResourceDecodeMemo)

	v := newDecodeMemoTestValidator(t, "3.1.0", withStaleMemo)
	assert.Nil(t, v.options.ResourceDecodeMemo)

	assert.Zero(t, stale.Len(), "warming must neither read from nor fill a memo it did not create")
}

func TestCacheWarming_DecodeMemoHoldsOneDocumentPerRenderedResource(t *testing.T) {
	purposes := []schema_validation.SchemaValidationPurpose{
		schema_validation.SchemaValidationPurposeGeneric,
		schema_validation.SchemaValidationPurposeRequestBody,
		schema_validation.SchemaValidationPurposeResponseBody,
	}
	// 3.0 documents are rewritten before decoding, 3.1 documents are not.
	for _, version := range []string{"3.1.0", "3.0.3"} {
		t.Run(version, func(t *testing.T) {
			options, memo := warmDecodeMemoTestSpec(t, version)

			schemas := schemaCacheEntryCount(options.SchemaCache)
			resources := schemaResourceCacheEntryCount(options.SchemaResourceCache)
			require.Equal(t, 4, schemas)
			require.Positive(t, resources)
			require.Less(t, resources, schemas, "several schemas must share a rendered resource")

			// The memo is keyed on the documents the resource cache rendered from: every rendered
			// resource has exactly one decoded document, and there is nothing else in the memo.
			// Which preparation variant it is stored under is up to the compiler helpers.
			sourceDocuments := make(map[*yaml.Node]struct{})
			options.SchemaResourceCache.Range(func(_ string, entry *cache.SchemaResourceCacheEntry) bool {
				sourceDocuments[entry.SourceRootNode] = struct{}{}
				return true
			})
			decoded := 0
			for source := range sourceDocuments {
				for _, purpose := range purposes {
					key := decodememo.Key{Source: source, Purpose: uint64(purpose)}
					for variant := 0; variant <= math.MaxUint8; variant++ {
						if _, found := memo.Load(key, uint8(variant)); found {
							decoded++
						}
					}
				}
			}
			assert.Equal(t, resources, decoded, "every rendered resource should have been decoded through the memo")
			assert.Equal(t, resources, memo.Len())
		})
	}
}

// missingResourceCache never returns what was stored, like a cache that evicts or copies.
type missingResourceCache struct{ stores int }

func (c *missingResourceCache) Load(string) (*cache.SchemaResourceCacheEntry, bool) {
	return nil, false
}
func (c *missingResourceCache) Store(string, *cache.SchemaResourceCacheEntry) { c.stores++ }
func (c *missingResourceCache) Range(func(string, *cache.SchemaResourceCacheEntry) bool) {
}
func (c *missingResourceCache) Release() {}

func TestCacheWarming_DecodeMemoDoesNotDependOnResourceCache(t *testing.T) {
	// When the resource cache does not hand back the same rendered bytes, or there is none,
	// every schema renders the document again. They are still all rendered from the same
	// source, so the memo must hold one decoded document per source, not one per schema.
	_, shared := warmDecodeMemoTestSpec(t, "3.1.0")
	require.Equal(t, 2, shared.Len(), "one decoded document each for request and response bodies")

	missing := &missingResourceCache{}
	for name, resourceCache := range map[string]cache.SchemaResourceCache{
		"always misses":       missing,
		"unusable zero value": &cache.DefaultSchemaResourceCache{},
		"no cache":            nil,
	} {
		t.Run(name, func(t *testing.T) {
			options, memo := warmDecodeMemoTestSpec(t, "3.1.0", config.WithSchemaResourceCache(resourceCache))

			require.Equal(t, 4, schemaCacheEntryCount(options.SchemaCache))
			assert.Equal(t, shared.Len(), memo.Len(), "one decoded document per source, not per schema")
			assert.Nil(t, options.ResourceDecodeMemo)
		})
	}
	assert.Equal(t, 4, missing.stores, "every schema rendered the document again, so the bytes were never shared")
}

func TestCacheWarming_DecodeMemoSkippedWhenWarmingIsDisabled(t *testing.T) {
	v := newDecodeMemoTestValidator(t, "3.1.0", config.WithSchemaCache(nil))

	assert.Nil(t, v.options.ResourceDecodeMemo)

	request := httptest.NewRequest(http.MethodPost, "/pets", strings.NewReader(`{"name": "Rex"}`))
	request.Header.Set("Content-Type", "application/json")
	valid, errs := v.ValidateHttpRequestSync(request)
	assert.True(t, valid, "%v", errs)
}

// TestCacheWarming_DecodeMemoKeepsValidationResults compares validators warmed with the memo
// against one that never uses it: without a schema cache nothing is warmed, and every schema is
// compiled on demand from a freshly decoded document.
func TestCacheWarming_DecodeMemoKeepsValidationResults(t *testing.T) {
	bodies := []struct {
		path, body        string
		request, response bool // whether the body is valid as a request and as a response
	}{
		{"/pets", `{"name": "Rex"}`, true, true},
		{"/pets", `{"name": "Rex", "friend": {"name": "Bo", "friend": {"name": "Al"}}}`, true, true},
		{"/pets", `{"name": "R"}`, false, false},
		{"/pets", `{"name": "Rex", "friend": {"name": "Bo", "friend": {}}}`, false, false},
		{"/pets", `{}`, false, false},
		{"/owners", `{"id": 1, "secret": "s", "pets": []}`, true, true},
		{"/owners", `{"id": 1, "secret": "s", "nickname": null, "pets": [{"name": "Rex"}]}`, true, true},
		{"/owners", `{"id": 1, "secret": "s", "nickname": "Al", "pets": [{"name": "Rex", "friend": {"name": "Bo"}}]}`, true, true},
		{"/owners", `{"id": 1, "secret": "s", "nickname": 7, "pets": []}`, false, false},
		{"/owners", `{"id": 1, "secret": "s", "pets": [{"name": "Rex"}, {"name": "R"}]}`, false, false},
		{"/owners", `{"id": 1, "secret": "s", "nickname": null}`, false, false},
		// The readOnly id is only required in responses, the writeOnly secret only in requests.
		{"/owners", `{"secret": "s", "pets": []}`, true, false},
		{"/owners", `{"id": 1, "pets": []}`, false, true},
		{"/owners", `{"pets": []}`, false, false},
	}

	// validate runs body through request and response validation and returns the sorted errors.
	validate := func(v Validator, path, body string) (requestErrs, responseErrs []string) {
		newRequest := func() *http.Request {
			request := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
			request.Header.Set("Content-Type", "application/json")
			return request
		}
		_, reqErrs := v.ValidateHttpRequestSync(newRequest())
		_, resErrs := v.ValidateHttpResponse(newRequest(), &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": {"application/json"}},
			Body:       io.NopCloser(strings.NewReader(body)),
		})
		return describeValidationErrors(reqErrs), describeValidationErrors(resErrs)
	}

	for _, version := range []string{"3.0.3", "3.1.0"} {
		t.Run(version, func(t *testing.T) {
			plain := newDecodeMemoTestValidator(t, version, config.WithSchemaCache(nil))
			require.Nil(t, plain.options.SchemaCache, "the baseline must not have been warmed")

			for name, memoized := range map[string]*validator{
				"resource cache":    newDecodeMemoTestValidator(t, version),
				"no resource cache": newDecodeMemoTestValidator(t, version, config.WithSchemaResourceCache(nil)),
			} {
				for _, test := range bodies {
					requestErrs, responseErrs := validate(memoized, test.path, test.body)
					plainRequestErrs, plainResponseErrs := validate(plain, test.path, test.body)

					assert.Equal(t, test.request, len(requestErrs) == 0, "%s: request %s %s: %v", name, test.path, test.body, requestErrs)
					assert.Equal(t, test.response, len(responseErrs) == 0, "%s: response %s %s: %v", name, test.path, test.body, responseErrs)
					assert.Equal(t, plainRequestErrs, requestErrs, "%s: request %s %s", name, test.path, test.body)
					assert.Equal(t, plainResponseErrs, responseErrs, "%s: response %s %s", name, test.path, test.body)
				}
			}
		})
	}
}

// describeValidationErrors flattens validation errors, including their schema failures, into
// sorted strings that can be compared between validators.
func describeValidationErrors(errs []*errors.ValidationError) []string {
	described := make([]string, 0, len(errs))
	for _, err := range errs {
		failures := make([]string, 0, len(err.SchemaValidationErrors))
		for _, failure := range err.SchemaValidationErrors {
			failures = append(failures, failure.FieldPath+" "+failure.KeywordLocation+" "+failure.Reason)
		}
		sort.Strings(failures)
		described = append(described, err.Message+" | "+err.Reason+" | "+strings.Join(failures, "; "))
	}
	sort.Strings(described)
	return described
}
