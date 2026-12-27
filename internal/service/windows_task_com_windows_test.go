//go:build windows

package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"antigravity-mobile/internal/wincom"
)

func TestClassifyWindowsTaskCOMError(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want windowsTaskErrorKind
	}{
		{name: "nil", err: nil, want: windowsTaskErrNone},
		{
			name: "invoke_not_found_scode",
			err:  &wincom.InvokeError{Method: "GetTask", HR: wincom.DispEException, SCode: 0x80070002},
			want: windowsTaskErrNotFound,
		},
		{
			name: "invoke_path_not_found_scode",
			err:  &wincom.InvokeError{Method: "GetTask", HR: wincom.DispEException, SCode: 0x80070003},
			want: windowsTaskErrNotFound,
		},
		{
			name: "invoke_access_denied_scode",
			err:  &wincom.InvokeError{Method: "GetTask", HR: wincom.DispEException, SCode: 0x80070005},
			want: windowsTaskErrAccessDenied,
		},
		{
			name: "invoke_other_rpc_error",
			err:  &wincom.InvokeError{Method: "GetTask", HR: wincom.DispEException, SCode: 0x800706BA},
			want: windowsTaskErrOther,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := classifyWindowsTaskCOMError(tc.err); got != tc.want {
				t.Fatalf("classifyWindowsTaskCOMError(%v) = %v, want %v", tc.err, got, tc.want)
			}
		})
	}
}

func TestRunWindowsCOMWithContextRespectsCancellation(t *testing.T) {
	canceledCtx, cancel := context.WithCancel(context.Background())
	cancel()

	called := false
	_, err := runWindowsCOMWithContext(canceledCtx, func() (int, error) {
		called = true
		return 4, nil
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if called {
		t.Fatalf("COM callback must not execute when ctx is already canceled")
	}

	shortCtx, shortCancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer shortCancel()
	done := make(chan struct{})
	defer close(done)
	_, err = runWindowsCOMWithContext(shortCtx, func() (int, error) {
		<-done
		return 4, nil
	})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want context.DeadlineExceeded", err)
	}
}
