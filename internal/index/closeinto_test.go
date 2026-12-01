package index

import (
	"errors"
	"io"
	"strings"
	"testing"
)

type fakeCloser struct {
	io.Reader
	closeErr error
}

func (c fakeCloser) Close() error { return c.closeErr }

func TestCloseInto(t *testing.T) {
	closeErr := errors.New("close failed")
	existing := errors.New("existing failure")

	tests := []struct {
		name     string
		err      error
		closeErr error
		wantErrs []error
	}{
		{"no errors", nil, nil, nil},
		{"close error only", nil, closeErr, []error{closeErr}},
		{"existing error only", existing, nil, []error{existing}},
		{"both errors", existing, closeErr, []error{existing, closeErr}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.err
			closeInto(&err, fakeCloser{Reader: strings.NewReader(""), closeErr: tt.closeErr})

			if len(tt.wantErrs) == 0 {
				if err != nil {
					t.Fatalf("err = %v, want nil", err)
				}
				return
			}
			for _, want := range tt.wantErrs {
				if !errors.Is(err, want) {
					t.Errorf("err = %v, want it to wrap %v", err, want)
				}
			}
		})
	}
}
