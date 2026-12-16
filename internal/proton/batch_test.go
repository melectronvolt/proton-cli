package proton

import (
	"encoding/json"
	"slices"
	"testing"
)

func TestBatchMatchesEachIDOnce(t *testing.T) {
	for _, tc := range []struct {
		entries string
		valid   bool
	}{
		{`{"ID":"b","Response":2},{"ID":"a","Response":1}`, true},
		{`{"LinkID":"b","Response":2},{"LinkID":"a","Response":1}`, true},
		{`{"Response":1},{"Response":2}`, true},
		{`{"ID":"b"},{"ID":"b"}`, false},
		{`{"LinkID":"x"},{"LinkID":"a"}`, false},
		{`{"Index":-1},{"Index":1}`, false},
		{`{"Index":0}`, false},
	} {
		var b Batch[int]
		if err := json.Unmarshal([]byte(`{"Responses":[`+tc.entries+`]}`), &b); err != nil {
			t.Fatal(err)
		}
		got, err := b.ForIDs([]string{"a", "b"})
		if (err == nil) != tc.valid || (tc.valid && !slices.Equal(got, []int{1, 2})) {
			t.Errorf("%s: got %v, %v", tc.entries, got, err)
		}
	}
}
