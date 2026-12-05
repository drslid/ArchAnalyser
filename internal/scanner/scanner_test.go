package scanner

import (
	"errors"
	"testing"
)

func TestCleanError(t *testing.T) {
	cases := []struct{ in, want string }{
		{
			in:   "operation error Organizations: ListAccounts, https response error StatusCode: 400, RequestID: e040f730-0b5b-412b-bda6-6d4033203669, AccessDeniedException: You don't have permissions to access this resource.",
			want: "operation error Organizations: ListAccounts, AccessDeniedException: You don't have permissions to access this resource.",
		},
		{
			in:   "operation error EC2: DescribeVpcs, https response error StatusCode: 403, RequestID: 1234-abcd, api error UnauthorizedOperation: not allowed",
			want: "UnauthorizedOperation: not allowed",
		},
	}
	for _, c := range cases {
		if got := CleanError(errors.New(c.in)); got != c.want {
			t.Errorf("%q\n got %q\nwant %q", c.in, got, c.want)
		}
	}
}
