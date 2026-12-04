package dataset

import (
	"errors"
	"strings"
	"testing"
)

func FuzzParseCSV(f *testing.F) {
	seeds := []struct {
		data      string
		hasHeader bool
		nulls     string
	}{
		{"id,name,active\n1,Ada,true\n2,Grace,false\n", true, ""},
		{"1,2,3\n4,5,6\n", false, ""},
		{"a,b\n\"unterminated,\n", true, ""},
		{"a,b\n1,\n", true, "NULL,\\N"},
		{"a,b\r\n1,2\r\n", true, ""},
		{"name\n\"Ada, Lovelace\"\n", true, ""},
		{"", true, ""},
		{"\xff\xfe", true, ""},
	}

	for _, seed := range seeds {
		f.Add([]byte(seed.data), seed.hasHeader, seed.nulls)
	}

	f.Fuzz(func(t *testing.T, data []byte, hasHeader bool, nulls string) {
		// Keep fuzzing bounded: the production byte limit is 5 MiB, and the seed
		// corpus plus the limit tests cover that boundary directly.
		if len(data) > 64<<10 || len(nulls) > 1<<10 {
			t.Skip()
		}

		options := ImportOptions{HasHeader: hasHeader}
		if nulls != "" {
			options.NullValues = strings.Split(nulls, ",")
		}

		parsed, err := ParseCSV(data, options)
		if err != nil {
			var importErr *ImportError
			if !errors.As(err, &importErr) {
				t.Fatalf("ParseCSV returned %T, want *dataset.ImportError: %v", err, err)
			}
			return
		}
		if parsed.Table == nil {
			t.Fatal("ParseCSV returned a nil table without an error")
		}
		if err := parsed.Table.Validate(); err != nil {
			t.Fatalf("inferred table is invalid: %v", err)
		}
		if parsed.Bytes != int64(len(data)) {
			t.Errorf("parsed.Bytes = %d, want %d", parsed.Bytes, len(data))
		}
	})
}
