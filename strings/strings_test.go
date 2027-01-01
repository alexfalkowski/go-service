package strings_test

import (
	"testing"

	"github.com/alexfalkowski/go-service/v4/bytes"
	"github.com/alexfalkowski/go-service/v4/slices"
	"github.com/alexfalkowski/go-service/v4/strings"
	"github.com/stretchr/testify/require"
)

// testBytesSink keeps conversion results observable for allocation assertions.
var testBytesSink []byte

func TestBuilderBuildsString(t *testing.T) {
	t.Parallel()

	var builder strings.Builder
	written, err := builder.WriteString("service/admin")

	require.NoError(t, err)
	require.Equal(t, len("service/admin"), written)
	require.Equal(t, "service/admin", builder.String())
}

func TestFieldsSplitsWhitespaceSeparatedStrings(t *testing.T) {
	t.Parallel()

	require.Equal(t, []string{"service", "admin", "metrics"}, strings.Fields("  service\tadmin\nmetrics  "))
}

func TestHasSuffixRecognizesSuffix(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		s      string
		suffix string
		want   bool
	}{
		{name: "matching suffix", s: "config.yaml", suffix: ".yaml", want: true},
		{name: "prefix only", s: "yaml.config", suffix: "yaml", want: false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			require.Equal(t, test.want, strings.HasSuffix(test.s, test.suffix))
		})
	}
}

func TestTrimPrefixRemovesLeadingPrefix(t *testing.T) {
	t.Parallel()

	require.Equal(t, "env:CONFIG", strings.TrimPrefix("env:env:CONFIG", "env:"))
}

func TestTrimFuncRemovesMatchingRunesFromBothEnds(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		s    string
		want string
	}{
		{name: "matching ends", s: "/éservice/éadminé/", want: "service/éadmin"},
		{name: "missing match", s: "service", want: "service"},
		{name: "nonmatching ends", s: " /service/ ", want: " /service/ "},
		{name: "all matching", s: "/é/", want: ""},
		{name: "empty input", s: "", want: ""},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got := strings.TrimFunc(test.s, func(r rune) bool { return r == '/' || r == 'é' })

			require.Equal(t, test.want, got)
		})
	}
}

func TestTrimLeftRemovesLeadingCutset(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		s      string
		cutset string
		want   string
	}{
		{name: "leading cutset", s: "///service/admin///", cutset: "/", want: "service/admin///"},
		{name: "unicode cutset", s: "/é/éservice/éadminé/", cutset: "é/", want: "service/éadminé/"},
		{name: "missing cutset", s: "service/", cutset: "/", want: "service/"},
		{name: "empty cutset", s: "/service/", cutset: "", want: "/service/"},
		{name: "all matching", s: "///", cutset: "/", want: ""},
		{name: "empty input", s: "", cutset: "/", want: ""},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			require.Equal(t, test.want, strings.TrimLeft(test.s, test.cutset))
		})
	}
}

func TestTrimLeftFuncRemovesLeadingMatchingRunes(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		s    string
		want string
	}{
		{name: "matching ends", s: "/éservice/éadminé/", want: "service/éadminé/"},
		{name: "missing match", s: "serviceé/", want: "serviceé/"},
		{name: "nonmatching ends", s: " /service/ ", want: " /service/ "},
		{name: "all matching", s: "/é/", want: ""},
		{name: "empty input", s: "", want: ""},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got := strings.TrimLeftFunc(test.s, func(r rune) bool { return r == '/' || r == 'é' })

			require.Equal(t, test.want, got)
		})
	}
}

func TestTrimRightRemovesTrailingCutset(t *testing.T) {
	t.Parallel()

	require.Equal(t, "/service/admin", strings.TrimRight("/service/admin///", "/"))
}

func TestTrimRightFuncRemovesTrailingMatchingRunes(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		s    string
		want string
	}{
		{name: "matching ends", s: "/éservice/éadminé/", want: "/éservice/éadmin"},
		{name: "missing match", s: "/éservice", want: "/éservice"},
		{name: "nonmatching ends", s: " /service/ ", want: " /service/ "},
		{name: "all matching", s: "/é/", want: ""},
		{name: "empty input", s: "", want: ""},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got := strings.TrimRightFunc(test.s, func(r rune) bool { return r == '/' || r == 'é' })

			require.Equal(t, test.want, got)
		})
	}
}

func TestTrimSuffixRemovesSingleTrailingSuffix(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		s      string
		suffix string
		want   string
	}{
		{name: "matching suffix", s: "config.yaml", suffix: ".yaml", want: "config"},
		{name: "repeated suffix", s: "config.yaml.yaml", suffix: ".yaml", want: "config.yaml"},
		{name: "prefix only", s: ".yaml.config", suffix: ".yaml", want: ".yaml.config"},
		{name: "partial suffix", s: "config.yml", suffix: ".yaml", want: "config.yml"},
		{name: "unicode suffix", s: "serviceé", suffix: "é", want: "service"},
		{name: "entire input", s: ".yaml", suffix: ".yaml", want: ""},
		{name: "empty suffix", s: "config.yaml", suffix: "", want: "config.yaml"},
		{name: "empty input", s: "", suffix: ".yaml", want: ""},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			require.Equal(t, test.want, strings.TrimSuffix(test.s, test.suffix))
		})
	}
}

func TestBytesConvertsStringsToEqualBytes(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		s    string
	}{
		{name: "empty", s: ""},
		{name: "non empty", s: "hello"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got := strings.Bytes(test.s)

			require.Len(t, got, len(test.s))
			if strings.IsEmpty(test.s) {
				require.Empty(t, got)
			} else {
				require.Equal(t, []byte(test.s), got)
			}
		})
	}
}

func TestBytesDoesNotAllocate(t *testing.T) {
	s := "hello"
	allocs := testing.AllocsPerRun(100, func() {
		testBytesSink = strings.Bytes(s)
	})

	require.Zero(t, allocs)
}

func TestIsEmptyRecognizesOnlyEmptyStrings(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		s    string
		want bool
	}{
		{name: "empty", s: "", want: true},
		{name: "space", s: " ", want: false},
		{name: "populated", s: "request", want: false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			require.Equal(t, test.want, strings.IsEmpty(test.s))
		})
	}
}

func TestIsAnyEmptyRecognizesAnyEmptyString(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		ss   []string
		want bool
	}{
		{name: "no strings", ss: []string{}, want: false},
		{name: "all populated", ss: []string{"request", "response"}, want: false},
		{name: "one empty", ss: []string{"request", "", "response"}, want: true},
		{name: "all empty", ss: []string{"", ""}, want: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			require.Equal(t, test.want, strings.IsAnyEmpty(test.ss...))
		})
	}
}

func TestJoinJoinsStringsWithSeparator(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		sep  string
		want string
		ss   []string
	}{
		{name: "no strings", sep: "/", ss: []string{}, want: ""},
		{name: "one string", sep: "/", ss: []string{"service"}, want: "service"},
		{name: "multiple strings", sep: "/", ss: []string{"service", "admin", "metrics"}, want: "service/admin/metrics"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			require.Equal(t, test.want, strings.Join(test.sep, test.ss...))
		})
	}
}

func TestConcatJoinsStringsWithoutSeparator(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		want string
		ss   []string
	}{
		{name: "no strings", ss: []string{}, want: ""},
		{name: "one string", ss: []string{"service"}, want: "service"},
		{name: "multiple strings", ss: []string{"service", "admin", "metrics"}, want: "serviceadminmetrics"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			require.Equal(t, test.want, strings.Concat(test.ss...))
		})
	}
}

func TestCutColonSplitsAtFirstColon(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		s          string
		wantBefore string
		wantAfter  string
		wantFound  bool
	}{
		{name: "env source", s: "env:NAME", wantBefore: "env", wantAfter: "NAME", wantFound: true},
		{name: "file source with later colon", s: "file:/tmp/a:b", wantBefore: "file", wantAfter: "/tmp/a:b", wantFound: true},
		{name: "missing colon", s: "literal", wantBefore: "literal", wantAfter: ""},
		{name: "leading colon", s: ":value", wantBefore: "", wantAfter: "value", wantFound: true},
		{name: "trailing colon", s: "env:", wantBefore: "env", wantAfter: "", wantFound: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			before, after, found := strings.CutColon(test.s)

			require.Equal(t, test.wantBefore, before)
			require.Equal(t, test.wantAfter, after)
			require.Equal(t, test.wantFound, found)
		})
	}
}

func TestCutAfterReturnsSuffixAfterFirstSeparator(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		s    string
		sep  string
		want string
	}{
		{name: "space", s: "GET /events", sep: strings.Space, want: "/events"},
		{name: "missing separator", s: "/events", sep: strings.Space, want: ""},
		{name: "first separator", s: "POST /events extra", sep: strings.Space, want: "/events extra"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			require.Equal(t, test.want, strings.CutAfter(test.s, test.sep))
		})
	}
}

func TestSplitSeqSplitsStringIntoSequence(t *testing.T) {
	t.Parallel()

	require.Equal(t, []string{"accept", "content-type"}, slices.Collect(strings.SplitSeq("accept,content-type", ",")))
}

func TestLastIndexReturnsFinalSubstringPosition(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		s      string
		substr string
		want   int
	}{
		{name: "last match", s: "/service/admin/metrics", substr: "/", want: 14},
		{name: "missing", s: "service", substr: "/", want: -1},
		{name: "empty substr", s: "service", substr: "", want: 7},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			require.Equal(t, test.want, strings.LastIndex(test.s, test.substr))
		})
	}
}

func TestCountReturnsSubstringOccurrences(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		s      string
		substr string
		want   int
	}{
		{name: "matches", s: "/greet.v1.Greeter/SayHello", substr: "/", want: 2},
		{name: "missing", s: "greet.v1.Greeter", substr: "/", want: 0},
		{name: "empty substr", s: "service", substr: "", want: 8},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			require.Equal(t, test.want, strings.Count(test.s, test.substr))
		})
	}
}

func TestNewReplacerReplacesConfiguredPairs(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		s      string
		oldnew []string
		want   string
	}{
		{name: "no pairs", s: "service", want: "service"},
		{name: "multiple pairs", s: "service/admin/service", oldnew: []string{"service", "api", "admin", "ops"}, want: "api/ops/api"},
		{name: "missing match", s: "service", oldnew: []string{"admin", "ops"}, want: "service"},
		{name: "empty input", oldnew: []string{"service", "api"}, want: ""},
		{name: "first matching pair wins", s: "ab", oldnew: []string{"a", "b", "ab", "c"}, want: "bb"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			replacer := strings.NewReplacer(test.oldnew...)

			require.Equal(t, test.want, replacer.Replace(test.s))
		})
	}
}

func TestNewReplacerPanicsForUnpairedString(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		oldnew []string
	}{
		{name: "one string", oldnew: []string{"service"}},
		{name: "three strings", oldnew: []string{"service", "api", "admin"}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			require.Panics(t, func() {
				strings.NewReplacer(test.oldnew...)
			})
		})
	}
}

func TestReplacerWriteStringWritesReplacedString(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer
	replacer := strings.NewReplacer("service", "api", "admin", "ops")
	want := "api/ops"

	written, err := replacer.WriteString(&buffer, "service/admin")

	require.NoError(t, err)
	require.Equal(t, len(want), written)
	require.Equal(t, want, buffer.String())
}

func TestReplaceAllReplacesEveryMatch(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		s    string
		old  string
		new  string
		want string
	}{
		{name: "replaces all matches", s: "service/admin/service", old: "service", new: "api", want: "api/admin/api"},
		{name: "missing match", s: "service", old: "admin", new: "api", want: "service"},
		{name: "empty old string", s: "api", old: "", new: "/", want: "/a/p/i/"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			require.Equal(t, test.want, strings.ReplaceAll(test.s, test.old, test.new))
		})
	}
}

func TestTrimRemovesLeadingAndTrailingCutset(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		s      string
		cutset string
		want   string
	}{
		{name: "trims cutset", s: "/service/admin/", cutset: "/", want: "service/admin"},
		{name: "trims repeated cutset", s: "::service::", cutset: ":", want: "service"},
		{name: "missing cutset", s: "service", cutset: "/", want: "service"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			require.Equal(t, test.want, strings.Trim(test.s, test.cutset))
		})
	}
}
